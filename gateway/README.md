# adk-gateway

ADK for Go の REST サーバーの前段に立つ認証付きリバースプロキシ。
認証された呼び出し元の identity を ADK の `RunAgentRequest.UserId` / Sessions API のパスに注入し、
ADK ツール内から `ctx.Session().UserID()` で **必ず認証済みユーザID** を参照できるようにする。

## 目的

ADK Go v0.1.0 の REST サーバーは認証層を持たず、ユーザ識別は以下の 2 系統で行われる:

1. `RunAgentRequest.UserId` — `POST /run`, `POST /run_sse` の JSON body
2. `/apps/{app_name}/users/{user_id}/...` — Sessions / Artifacts / Eval API のパスセグメント

このままだと呼び出し元が任意の `userId` を名乗れてしまうため、Gateway で認証 → 認証済み identity をリクエストに注入する。

## ファイル構成

| Path | 役割 |
| --- | --- |
| `auth.go` | `Authenticator` interface、`StaticTokenAuthenticator` (dev)、`HeaderAuthenticator` (IAP 等の前段プロキシ用) |
| `auth_google.go` | `GoogleIDTokenAuthenticator` (Cloud Run service-to-service / OIDC ID token) |
| `gateway.go` | リバースプロキシ本体、認証ミドルウェア、`userId` 注入・整合性検証 |
| `gateway_test.go` | 401、公開パス、body 注入、パス整合性、IAP プレフィックス除去のテスト |
| `cmd/gateway/main.go` | エントリポイント (環境変数で設定) |

## ADK 連携の挙動

リクエスト受信時に Gateway が行うこと:

1. `Authenticator.Authenticate(r)` で `AuthenticatedUser{UserID, Email, Claims}` を得る
2. `POST /run`, `POST /run_sse` — body の `userId` を **認証済み UserID で上書き** (既存値が異なる場合は 400 で拒否)
3. `/apps/{app}/users/{user_id}/...` — path の `{user_id}` が **認証済み UserID と一致するか検証** (不一致は 400)
4. 上流転送前に `Authorization` ヘッダを **削除**
5. `X-Adk-User-Id` / `X-Adk-User-Email` を上流リクエストに付与
6. `PublicPaths` (例: `/healthz`) は認証をバイパス

これにより ADK 側のツール内では `ctx.Session().UserID()` が必ず認証済みユーザID になり、呼び出し元によるなりすましは不可能になる。

## 設定 (環境変数)

| 変数 | デフォルト | 説明 |
| --- | --- | --- |
| `ADK_UPSTREAM_URL` | (必須) | 上流 ADK サーバの REST API ベース URL (ADK `web api` ランチャー利用時は `http://127.0.0.1:8000/api`) |
| `LISTEN_ADDR` | `:8080` | Gateway の Listen アドレス |
| `AUTH_MODE` | `static` | `static` / `header` / `google_idtoken` |

### `AUTH_MODE=static` (開発・テスト用)

固定の Bearer トークンを 1 つ受け付ける。

| 変数 | デフォルト | 説明 |
| --- | --- | --- |
| `DEV_BEARER_TOKEN` | (必須) | クライアントが提示する Bearer トークン |
| `DEV_USER_ID` | `dev-user` | そのトークンに対する `userId` |
| `DEV_USER_EMAIL` | (空) | 任意。`X-Adk-User-Email` に注入される |

### `AUTH_MODE=google_idtoken` (Cloud Run service-to-service など)

Google が発行した OIDC ID トークン (`gcloud auth print-identity-token` 等) を `idtoken.Validate` で検証する。

| 変数 | デフォルト | 説明 |
| --- | --- | --- |
| `OIDC_AUDIENCE` | (必須) | ID トークンの audience。通常は Gateway 自身の URL |

`UserID` は ID トークンの `sub` claim、空なら `email` を採用する。

### `AUTH_MODE=header` (GCP IAP 等の前段プロキシ配下)

信頼できる前段プロキシが付与した identity ヘッダを使う。**前段がクライアント由来の同名ヘッダを必ず剥がしている前提**で利用すること。

| 変数 | デフォルト | 説明 |
| --- | --- | --- |
| `USER_ID_HEADER` | `X-Goog-Authenticated-User-Id` | UserID を運ぶヘッダ |
| `USER_EMAIL_HEADER` | `X-Goog-Authenticated-User-Email` | Email を運ぶヘッダ |

IAP の `accounts.google.com:` プレフィックスは自動で除去される。

## 起動例

### 開発 (static)

```bash
# 1) ADK サーバ (api サブランチャーは /api 配下に REST API を公開)
go run ./cmd/agent web --port 8000 api

# 2) Gateway
ADK_UPSTREAM_URL=http://127.0.0.1:8000/api \
DEV_BEARER_TOKEN=secret-dev-token \
DEV_USER_ID=alice \
DEV_USER_EMAIL=alice@example.com \
go run ./gateway/cmd/gateway

# 3) 呼び出し
curl -H 'Authorization: Bearer secret-dev-token' \
     -H 'Content-Type: application/json' \
     -d '{"appName":"tungstrix","sessionId":"s1","newMessage":{"parts":[{"text":"hello"}]}}' \
     http://127.0.0.1:8080/run
```

### Cloud Run (google_idtoken)

```bash
ADK_UPSTREAM_URL=http://127.0.0.1:8000/api \
AUTH_MODE=google_idtoken \
OIDC_AUDIENCE=https://gateway-xxxx-an.a.run.app \
go run ./gateway/cmd/gateway

# クライアント
TOKEN=$(gcloud auth print-identity-token \
  --audiences=https://gateway-xxxx-an.a.run.app)
curl -H "Authorization: Bearer $TOKEN" https://gateway-xxxx-an.a.run.app/list-apps
```

### IAP の後段 (header)

```bash
ADK_UPSTREAM_URL=http://127.0.0.1:8000/api \
AUTH_MODE=header \
go run ./gateway/cmd/gateway
```

## 公開エンドポイント

| Method | Path | 認証 | 備考 |
| --- | --- | --- | --- |
| GET | `/healthz` | bypass | デフォルトの `PublicPaths` |
| POST | `/run`, `/run_sse` | 必須 | body の `userId` を上書き |
| GET | `/list-apps` | 必須 | そのまま転送 |
| GET/POST/DELETE | `/apps/{app}/users/{user_id}/...` | 必須 | path の `user_id` を検証 |
| (その他) | (任意) | 必須 | 認証のみ行いそのまま転送 |

## 拡張

`Authenticator` interface を満たせば任意の検証方式を差し込める:

```go
type Authenticator interface {
    Authenticate(r *http.Request) (*AuthenticatedUser, error)
}
```

エラーは `fmt.Errorf("%w: ...", gateway.ErrUnauthenticated)` で包むと 401、それ以外は 500 を返す。

## テスト

```bash
go test ./gateway/...
```
