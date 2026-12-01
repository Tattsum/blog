package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tattsum/blog/backend/internal/domain/post"
	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/go-sql-driver/mysql"
)

type PostRepository struct {
	db *sql.DB
}

func NewPostRepository(db *sql.DB) *PostRepository {
	return &PostRepository{db: db}
}

func (r *PostRepository) Create(ctx context.Context, p *post.Post) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create post %s: %w", p.ID, err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO posts (id, title, slug, body_markdown, summary, thumbnail_url, status, created_at, updated_at, published_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Title, p.Slug.String(), p.BodyMarkdown, p.Summary, nullString(p.ThumbnailURL), int32(p.Status),
		p.CreatedAt, p.UpdatedAt, nullTime(p.PublishedAt),
	)
	if err != nil {
		return postWriteError(fmt.Sprintf("insert post %s", p.ID), err)
	}
	if err := insertPostTags(ctx, tx, p.ID, p.TagIDs); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create post %s: %w", p.ID, err)
	}
	return nil
}

type postReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func postColumns(omitBody bool) string {
	body := "p.body_markdown"
	if omitBody {
		body = "''"
	}
	return "p.id, p.title, p.slug, " + body + ", p.summary, p.thumbnail_url, p.status, p.created_at, p.updated_at, p.published_at"
}

func scanPost(row interface{ Scan(...any) error }) (*post.Post, error) {
	var p post.Post
	var thumbnailURL sql.NullString
	var publishedAt sql.NullTime
	if err := row.Scan(&p.ID, &p.Title, &p.Slug, &p.BodyMarkdown, &p.Summary, &thumbnailURL, &p.Status, &p.CreatedAt, &p.UpdatedAt, &publishedAt); err != nil {
		return nil, err
	}
	p.ThumbnailURL = nullStringVal(thumbnailURL)
	p.PublishedAt = nullTimePtr(publishedAt)
	return &p, nil
}

func (r *PostRepository) GetByID(ctx context.Context, id string) (*post.Post, error) {
	return getOnePost(ctx, r.db, "p.id = ?", id)
}

func (r *PostRepository) GetBySlug(ctx context.Context, slug post.Slug) (*post.Post, error) {
	return getOnePost(ctx, r.db, "p.slug = ?", slug.String())
}

func getOnePost(ctx context.Context, reader postReader, predicate string, value string) (*post.Post, error) {
	p, err := scanPost(reader.QueryRowContext(ctx, "SELECT "+postColumns(false)+" FROM posts p WHERE "+predicate, value))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		// value は公開の GetPost から未検証のまま届く id・slug なので、ログに出る文言には入れない。
		return nil, fmt.Errorf("get post: %w", err)
	}
	rows, err := reader.QueryContext(ctx, `SELECT tag_id FROM post_tags WHERE post_id = ? ORDER BY tag_id`, p.ID)
	if err != nil {
		return nil, fmt.Errorf("query tag ids of post %s: %w", p.ID, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var tagID string
		if err := rows.Scan(&tagID); err != nil {
			return nil, fmt.Errorf("scan tag ids of post %s: %w", p.ID, err)
		}
		p.TagIDs = append(p.TagIDs, tagID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tag ids of post %s: %w", p.ID, err)
	}
	return p, nil
}

func (r *PostRepository) List(ctx context.Context, filter repository.ListPostsFilter) ([]*post.Post, int64, error) {
	limit := filter.PageSize
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := (int64(max(filter.Page, 1)) - 1) * int64(limit)
	from := " FROM posts p"
	var args []any
	if filter.TagID != "" {
		from += " INNER JOIN post_tags pt ON pt.post_id = p.id AND pt.tag_id = ?"
		args = append(args, filter.TagID)
	}
	var predicates []string
	if filter.Status != post.StatusUnspecified {
		predicates = append(predicates, "p.status = ?")
		args = append(args, filter.Status)
	}
	if filter.Query != "" {
		predicates = append(predicates, "(p.title LIKE ? OR p.body_markdown LIKE ? OR p.summary LIKE ?)")
		like := "%" + filter.Query + "%"
		args = append(args, like, like, like)
	}
	if len(predicates) > 0 {
		from += " WHERE " + strings.Join(predicates, " AND ")
	}

	var count int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*)"+from, args...).Scan(&count); err != nil {
		return nil, 0, fmt.Errorf("count posts: %w", err)
	}
	listQuery := "SELECT " + postColumns(filter.OmitBody) + from + " ORDER BY p.updated_at DESC, p.id DESC LIMIT ? OFFSET ?" //nolint:gosec // postColumns と from は固定の SQL 断片と ? だけで、値は args で渡す
	rows, err := r.db.QueryContext(ctx, listQuery, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list posts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	list := make([]*post.Post, 0, limit)
	postIDs := make([]string, 0, limit)
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan listed post: %w", err)
		}
		list = append(list, p)
		postIDs = append(postIDs, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate listed posts: %w", err)
	}

	tagMap, err := r.getTagIDsByPostIDs(ctx, postIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, p := range list {
		p.TagIDs = tagMap[p.ID]
	}
	return list, count, nil
}

func (r *PostRepository) Update(ctx context.Context, id string, expectedUpdatedAt *time.Time, change func(*post.Post, time.Time) error) (*post.Post, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update post %s: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()
	p, err := getOnePost(ctx, tx, "p.id = ? FOR UPDATE", id)
	if err != nil {
		return nil, fmt.Errorf("lock post %s: %w", id, err)
	}
	if p == nil {
		return nil, repository.ErrPostNotFound
	}
	if expectedUpdatedAt != nil && !p.UpdatedAt.Equal(*expectedUpdatedAt) {
		return nil, repository.ErrPostChanged
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(p.UpdatedAt) {
		now = p.UpdatedAt.Add(time.Microsecond)
	}
	oldTags := slices.Clone(p.TagIDs)
	if err := change(p, now); err != nil {
		return nil, err
	}
	p.UpdatedAt = now
	_, err = tx.ExecContext(ctx,
		`UPDATE posts SET title=?, slug=?, body_markdown=?, summary=?, thumbnail_url=?, status=?, updated_at=?, published_at=? WHERE id=?`,
		p.Title, p.Slug.String(), p.BodyMarkdown, p.Summary, nullString(p.ThumbnailURL), int32(p.Status), p.UpdatedAt, nullTime(p.PublishedAt), id,
	)
	if err != nil {
		return nil, postWriteError(fmt.Sprintf("update post %s", id), err)
	}
	if !slices.Equal(oldTags, p.TagIDs) {
		if _, err := tx.ExecContext(ctx, "DELETE FROM post_tags WHERE post_id = ?", id); err != nil {
			return nil, fmt.Errorf("delete tags of post %s: %w", id, err)
		}
		if err := insertPostTags(ctx, tx, id, p.TagIDs); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update post %s: %w", id, err)
	}
	return p, nil
}

func (r *PostRepository) Delete(ctx context.Context, id string) error {
	if _, err := r.db.ExecContext(ctx, "DELETE FROM posts WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete post %s: %w", id, err)
	}
	return nil
}

func (r *PostRepository) getTagIDsByPostIDs(ctx context.Context, postIDs []string) (map[string][]string, error) {
	if len(postIDs) == 0 {
		return map[string][]string{}, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(postIDs)), ",")
	args := make([]any, 0, len(postIDs))
	for _, id := range postIDs {
		args = append(args, id)
	}
	q := fmt.Sprintf( //nolint:gosec // placeholders は ? とカンマだけで、値は args で渡す
		`SELECT post_id, tag_id FROM post_tags WHERE post_id IN (%s) ORDER BY post_id, tag_id`,
		placeholders,
	)
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query tag ids of posts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string][]string, len(postIDs))
	for rows.Next() {
		var postID, tagID string
		if err := rows.Scan(&postID, &tagID); err != nil {
			return nil, fmt.Errorf("scan tag ids of posts: %w", err)
		}
		out[postID] = append(out[postID], tagID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tag ids of posts: %w", err)
	}
	for _, id := range postIDs {
		if _, ok := out[id]; !ok {
			out[id] = []string{}
		}
	}
	return out, nil
}

func insertPostTags(ctx context.Context, tx *sql.Tx, postID string, tagIDs []string) error {
	for _, tagID := range tagIDs {
		_, err := tx.ExecContext(ctx, "INSERT INTO post_tags (post_id, tag_id) VALUES (?, ?)", postID, tagID)
		if err != nil {
			var dbErr *mysql.MySQLError
			if errors.As(err, &dbErr) && (dbErr.Number == 1062 || dbErr.Number == 1452) {
				return repository.ErrInvalidTags
			}
			return fmt.Errorf("insert tag %s of post %s: %w", tagID, postID, err)
		}
	}
	return nil
}

func postWriteError(operation string, err error) error {
	var dbErr *mysql.MySQLError
	if errors.As(err, &dbErr) && dbErr.Number == 1062 {
		return repository.ErrSlugTaken
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func nullTimePtr(n sql.NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	return &n.Time
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullStringVal(n sql.NullString) string {
	if !n.Valid {
		return ""
	}
	return n.String
}
