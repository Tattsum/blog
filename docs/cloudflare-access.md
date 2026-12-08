# Cloudflare Access による管理画面の保護

管理画面（`/admin`）と管理者のログインを、Cloudflare Access（Zero Trust）で許可した人だけに限るための設計と手順です。translate.tattsum.com と同じ Cloudflare アカウント・同じ許可リストを使います。記事の閲覧は今までどおり誰でもできます。

このリポジトリは公開されています。Access のチームドメイン、AUD タグ、許可したメールアドレスは、このファイルにもコミットにも PR にも書きません。値は Zero Trust のダッシュボード、Cloud Run の環境変数、`.gitignore` 済みの `terraform/terraform.tfvars` にだけ置きます。

---

## 仕組み

### 守るもの・守らないもの

記事のページ、公開記事とタグを返す RPC、`/asset/*` の画像は、Access の外に置いたままです。読者や検索エンジンへの影響はありません。

Access で守るのは `tattsum.com/admin` 以下です。未認証のブラウザは Access のログイン画面へリダイレクトされます。

ただし `/admin` は画面を配るだけで、管理操作の実体は Cloud Run の API です。API は `run.app` の URL でも `tattsum.com/api` でも直接呼べるので、エッジの Access だけでは管理操作を止められません。そこで、管理者のセッションを発行する入口である `AuthService.Login` と、セッションを入れ替える `AuthService.ChangePassword` を、API 側で Access の JWT を検証してから処理するようにしています。

### Login とパスワード変更の経路

管理画面は Login とパスワード変更（ChangePassword）だけを、同一オリジンの `/admin/api/blog.v1.AuthService/Login` と `/admin/api/blog.v1.AuthService/ChangePassword` に送ります。このパスは `/admin` 以下なので、Access は検証済みの JWT を `Cf-Access-Jwt-Assertion` ヘッダーに付けてフロントの Worker に渡します。Worker の route handler は、このヘッダーと Connect のヘッダーだけを残して、`API_ORIGIN`（Cloud Run の URL）の同じ RPC へ中継します。Cookie と `X-Admin-Key` は中継しません。`Authorization` は、セッションから本人を特定する ChangePassword の経路だけが渡し、Login は渡しません。

ほかの管理 RPC と `/upload` は中継を通さず、今までどおり `tattsum.com/api` にセッショントークン付きで送ります。大きな動画のアップロードを Worker で中継しないためです。

### API が確かめること

API に `ACCESS_TEAM_DOMAIN` と `ACCESS_AUD` を設定すると、Login と ChangePassword は次をすべて満たす JWT が無いかぎり、メールやパスワードを照合する前に `permission_denied` を返します。

- 署名が RS256 で、チームドメインの `/cdn-cgi/access/certs` が配る鍵で検証できる。
- `iss` がチームドメインと一致する。
- `aud` に管理画面用アプリの AUD タグが含まれる。同じチームの translate 用アプリの JWT は、`iss` と鍵が同じでも `aud` が違うので通りません。
- `exp` と `nbf` が有効期間内である。
- `email` クレームがある。サービストークンの JWT には `email` が無いので通りません。

チームドメインから公開鍵を取得できない（応答が 200 以外、接続できない、5 秒以内に応答が無い）ときは、トークンの良し悪しを判断できないので `unavailable` を返し、Error ログを出します。どちらの場合もログインは通しません。

同じ設定のとき、API は `ADMIN_API_KEY` を無視し、`X-Admin-Key` では管理操作ができなくなります。静的な鍵は Login を通らずに管理者権限を得られるので、残すと Access を迂回できるためです。

### 受け入れているリスク

Access を確かめるのは Login とパスワード変更のときだけです。ログイン後のセッショントークンは、Cloudflare を通らない経路（`run.app` 直や `tattsum.com/api` 直）からも有効期限（24 時間）まで使えます。Access の許可リストから人を外しても、その人がすでに持っているセッションは最長 24 時間残ります。すぐに止めたいときは、DB 管理者が `admin_sessions` から該当する行を削除します。

### その他の閉じた経路

`frontend/wrangler.jsonc` で `workers_dev` と `preview_urls` を `false` にしています。ホスト名に掛けた Access は `blog.<アカウント>.workers.dev` やバージョンごとのプレビュー URL を守らないので、これらは使いません。

---

## 設定値の置き場所

| 設定 | 置き場所 | 備考 |
| --- | --- | --- |
| `ACCESS_TEAM_DOMAIN` | Cloud Run の環境変数。Terraform 変数 `access_team_domain` にも同じ値を書く | `https://<チーム名>.cloudflareaccess.com` の形。未認証で `/admin` を開いたときのリダイレクト先のホストと同じ |
| `ACCESS_AUD` | Cloud Run の環境変数。Terraform 変数 `access_aud` にも同じ値を書く | 管理画面用 Access アプリの「Application Audience (AUD) Tag」 |
| `API_ORIGIN` | `frontend/.env.production` | Login の中継先（Cloud Run の URL）。OpenNext がビルド時に取り込み、Worker は実行時に `process.env` から読む。`next dev` で未設定なら `http://localhost:8080` を使う |

`access_team_domain` と `access_aud` は、両方指定するか両方空にします。片方だけだと `terraform plan` が失敗し、Cloud Run の環境変数に片方だけ入れた場合は API が起動しません。両方空のときは検証が無効で、ローカル開発と同じく Access なしでログインでき、`X-Admin-Key` も使えます。Cloud Run で無効のまま動いていると、API は起動時に警告ログを出します。

---

## 切り替え手順

順番を守ってください。手順 3 を手順 2 より先に行うと、Access の JWT がどこからも届かず、誰も管理画面にログインできなくなります。

### 手順 1: コードをデプロイする（検証はまだ無効）

API は main への push で CI がデプロイし、フロントは Cloudflare の Git 連携でデプロイされます。Terraform の Access の値はまだ入れません。

- `https://blog.<アカウント>.workers.dev/` が 200 を返さなくなったことを確かめます。
- Access アプリの作成前で、API の JWT 検証も無効な間は、`/admin/api/blog.v1.AuthService/Login` に空の JSON（`{}`）を `Content-Type: application/json` で POST すると、API が 400（`invalid_argument`）を返します。
- 管理画面に今までどおりメールとパスワードでログインできることを確かめます。

### 手順 2: Access アプリを作る

Zero Trust のダッシュボードで、translate.tattsum.com と同じアカウントを開きます。

- Access controls → Applications → Add an application → セルフホスト → パブリック DNS を選びます。
- サブドメインは空、ドメインは `tattsum.com`、パスは `admin` にします。
- ポリシーは translate.tattsum.com と同じ許可リストのポリシーを選びます。そのポリシーが translate のアプリに紐づいたレガシーなポリシーで選べないときは、再利用可能なポリシーに変換してから選びます。
- 利用可能なすべての ID プロバイダーを受け入れ、セッション期間は 24 時間にします。
- 保存したら、アプリの AUD タグを控えます。

作成後、未認証で次を確かめます。Cloudflare の公式ドキュメントには、パスの一致が前方一致か区切り単位かが書かれていません。このため、Login の中継パスが守られていることも、ここで実際に確かめます。2026-12-01 に作ったときは、`/admin`・`/admin/posts`・Login の中継パスが 302 になり、`/adminx` は Access の対象外（Next の 404）でした。パスは `/` で区切った単位で一致しています。

```bash
curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' https://tattsum.com/admin
curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' -X POST https://tattsum.com/admin/api/blog.v1.AuthService/Login
curl -s -o /dev/null -w '%{http_code}\n' https://tattsum.com/
```

上の 2 つが 302 で `cloudflareaccess.com` へのリダイレクトになり、トップページは 200 のままであれば成功です。2 つ目（Login の中継パス）が 302 にならないときは、手順 3 に進まないでください。Access アプリのパスの指定を見直し、302 になるまで確かめ直します。続けて、許可したアカウントでブラウザから `/admin` を開き、ログインできることを確かめます。この時点の API はまだ JWT を検証していないので、ログインできても JWT が API まで届いていることの確認にはなりません。それを確かめられるのは手順 3 です。

同じチームの別のアプリ（translate.tattsum.com など）に Access でログイン済みのブラウザでは、Access のログイン画面は出ずに、そのまま管理画面が開きます。Access の画面を確かめたいときは、シークレットウィンドウで開きます。

### 手順 3: API で Access の JWT を必須にする

Cloud Run の環境変数に `ACCESS_TEAM_DOMAIN` と `ACCESS_AUD` を足します。入れ方は、Terraform の state が本番と一致しているかで変わります。

#### Terraform の state が本番と一致しているかを先に確かめる

2026-12-01 に Access を有効にした時点では、一致していませんでした。手元の `terraform/terraform.tfstate` には、API 専用の DB ユーザー（`google_sql_user.blog_api`）とその DSN、R2 の Secret Manager がありませんでした。`terraform/README.md` の「3. Cloud SQL の準備と既存環境の切り替え」が、本番に未適用だったためです。この状態で `terraform apply` すると、Access の 2 つの値と一緒に DB ユーザーの切り替えまで走り、DB 側の権限を用意していなければ API が止まります。そのため、このときは下の gcloud の手順を使いました。

同じ日のうちに、その切り替えも本番に適用しました。いまは state と本番が一致しているので、手順 3 をやり直すときは Terraform で入れられます。

state にあるリソースは、値を出さずに次のように一覧できます。

```bash
jq -r '.resources[] | "\(.type).\(.name)"' terraform/terraform.tfstate | sort
```

#### state が一致していないとき: gcloud で環境変数だけを足す

2026-12-01 の切り替えでは、この手順を使いました。先に、今の環境変数の名前だけを表示して、`ACCESS_` で始まるものが無いことを確かめます。値は表示しません。

```bash
gcloud run services describe blog-backend --project "$GCP_PROJECT_ID" --region asia-northeast1 \
  --format='value(spec.template.spec.containers[0].env[].name)' | tr ';' '\n'
```

続けて、2 つの値を足します。新しいリビジョンが作られ、イメージとほかの設定はそのまま残ります。Cloud Run は、明示的に変えない設定を次のリビジョンに引き継ぐので、このあとの CI のデプロイ（イメージだけを更新する）でも値は残ります。

```bash
gcloud run services update blog-backend --project "$GCP_PROJECT_ID" --region asia-northeast1 \
  --update-env-vars=ACCESS_TEAM_DOMAIN=<チームドメイン>,ACCESS_AUD=<AUD タグ>
```

あとで Terraform の切り替えを適用したときに値が消えないよう、`terraform/terraform.tfvars` にも `access_team_domain` と `access_aud` を書いておきます。

#### state が一致しているとき: Terraform で入れる

値を入れる前に `terraform init` で `versions.tf` のプロバイダに揃え、今のまま `terraform plan` して想定外の差分が無いことを確かめておきます。そのうえで `terraform/terraform.tfvars` に `access_team_domain` と `access_aud` を書き、`terraform plan` で Cloud Run の env に `ACCESS_TEAM_DOMAIN` と `ACCESS_AUD` が足されるだけであることを確かめてから `terraform apply` します。

#### 適用後の確認

新しいリビジョンに全トラフィックが向いたら、次を確かめます。

- 管理画面で一度ログアウトし、もう一度ログインできることを確かめます。Access の JWT が中継を通って API に届いていることを確かめられるのは、ここが初めてです。ログインできなければ、すぐに「戻し方」の手順で 2 つの値を空にします。
- Cloudflare を通らない Login が拒否されることを確かめます。どちらも `permission_denied` が返れば成功です。

```bash
API="$(terraform -chdir=terraform output -raw cloud_run_url)"
for base in "$API" https://tattsum.com/api; do
  curl -s -X POST -H 'Content-Type: application/json' \
    -d '{"email":"nobody@example.com","password":"x"}' \
    "$base/blog.v1.AuthService/Login"
  echo
done
```

- 公開記事の一覧が引き続き取れることを確かめます。

```bash
curl -s -o /dev/null -w '%{http_code}\n' -X POST -H 'Content-Type: application/json' \
  -d '{"pageSize":1}' https://tattsum.com/api/blog.v1.PostService/ListPosts
```

手順 3 より前に発行したセッションは、最長 24 時間で失効します。すぐに無効にしたいときは、DB 管理者が `admin_sessions` の行を削除します。

### ログインできないとき

管理画面のログインで「Cloudflare Access の認証を確認できませんでした。ページを再読み込みしてから…」と出たら、`/admin` を再読み込みして Access に入り直します。再度ログインしても失敗し、Cloud Run のログに `login rejected without Cloudflare Access` があれば、手順 2 で Login の中継パスを確認します。

2026年12月1日には、本番のログイン中継が HTTP 403 と Cloudflare の `error code: 1003` を返しました。当時の `wrangler.jsonc` では、トップレベルの `API_ORIGIN` が `http://localhost:8080` でした。本番でこの値を使った可能性がありますが、当時のデプロイコマンドと中継先の実際の値は未確認です。

「しばらくしてから…」と出るときは、API が Access の公開鍵を取得できていません。Cloud Run のログに `cloudflare access keys unavailable` が Error で出ます。`access_team_domain` の値と、Cloud Run からチームドメインへの外向きの通信を確かめます。

API が起動しないときは、Cloud Run のログで `cloudflare access configuration` を探します。`access_team_domain` と `access_aud` の片方だけが入っているか、チームドメインの形が違います。

### 戻し方

Cloud Run から `ACCESS_TEAM_DOMAIN` と `ACCESS_AUD` を外すと、Login は Access なしで通り、`X-Admin-Key` も再び使えるようになります。gcloud で入れた場合は、次のコマンドで外します。`terraform/terraform.tfvars` の 2 つの値も空にしておきます。残したまま次に `terraform apply` すると、検証が再び有効になります。

```bash
gcloud run services update blog-backend --project "$GCP_PROJECT_ID" --region asia-northeast1 \
  --remove-env-vars=ACCESS_TEAM_DOMAIN,ACCESS_AUD
```

Terraform で入れた場合は、`access_team_domain` と `access_aud` を空にして `terraform apply` します。Access アプリを消すのは、どちらの場合も環境変数を外した後にしてください。API の検証を有効にしたまま Access アプリだけを消すと、Login に JWT が届かず、管理画面にログインできなくなります。
