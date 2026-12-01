import Link from "next/link";

type Props = {
  pathname: string;
  query?: Record<string, string>;
  page: number;
  pageSize: number;
  totalCount: number;
};

export function Pagination({ pathname, query, page, pageSize, totalCount }: Props) {
  const lastPage = Math.max(1, Math.ceil(totalCount / pageSize));
  if (page === 1 && lastPage === 1) return null;
  const href = (target: number) => ({ pathname, query: { ...query, page: target } });
  return (
    <nav aria-label="ページ送り" className="pagination">
      {page > 1 && <Link href={href(Math.min(lastPage, page - 1))}>前のページ</Link>}
      <span>{page} ページ目（全 {totalCount} 件）</span>
      {page < lastPage && <Link href={href(page + 1)}>次のページ</Link>}
    </nav>
  );
}
