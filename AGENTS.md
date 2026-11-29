# btw-memo 開発ガイドライン（Project Rules）

このリポジトリの仕様の正（Single Source of Truth）は `BTW_MEMO_DESIGN.md` である。
**設計・実装・リファクタリングに着手する前に、必ず以下の原則を確認し、`BTW_MEMO_DESIGN.md` の該当セクションを読んでから作業すること。**

---

## 1. 実装前の参照ルール（`BTW_MEMO_DESIGN.md`）

| 作業内容 | 必ず読むセクション |
| :--- | :--- |
| 画面・UI・エディタ・`btw` 分岐・`#タグ`・グラフ・複数ページ | §3 画面構成と機能仕様 / §4 キーボード操作一覧 |
| 構成・ディレクトリ・インフラ方針 | §5 技術スタックとアーキテクチャ |
| DB マイグレーション・クエリ・`root` 再定義（Promote） | §6 データモデル・DB スキーマ設計 |
| 認証・Clerk・ユーザー隔離・Webhook・フロント側隔離 | §7 ユーザー隔離・認証・セキュリティ設計 |
| フェーズ単位の実装・完了条件（Done）確認 | §8 実装ロードマップ |

- 仕様を変更・追加した場合は、コードと同時に `BTW_MEMO_DESIGN.md` も更新して乖離させないこと。

---

## 2. コンセプトと設計原則（厳守）

`btw-memo` は **コマンドレスな Git 的分岐（縦の文脈）** と **Scrapbox 風インライン `#タグ`（横の連想）** を、普通のメモ帳の書き心地に統合した Web アプリ。以下を絶対に崩さない：

- **1ブランチ ＝ 1枚の完全な自由テキストメモ**: ネイティブ `<textarea>` ＋ 同一メトリクスの透明 backdrop を重ねる（ブロック枠強制やキャレットずれを起こす装飾はしない。`Enter` / 複数行選択 / IME / `⌘Z` を OS 標準通りに保つ）。
- **無限キャンバスにしない**: 常に固定スケールの **2ペイン（左＝親メモ、右＝現在の `btw` / `#タグ` 関連一覧 / 余白一覧）**。右ペインからさらに `btw` したら右を左へスライドさせる。
- **親メモを flush（非表示化）しない**: `btw` や `#タグ` 一覧を開いても左ペインに親メモを残す。
- **merge なしの純粋な分岐ツリー（木構造）**: 統合機能は作らず、育った `btw` は配下ごと新ページの `root` へ再定義（Promote）できる。
- **フラットな複数ページ管理**: フォルダ階層は作らない。新規作成時にタイトル入力を求めず、`root` メモの 1 行目をタイトルとする。
- **全ページ横断のインライン `#タグ`**: 見出し（`# 見出し`）・URL フラグメント・直後の句読点を誤爆除外し、`Tab` で補完（`Enter` は奪わない）。
- **Git コマンドを一切打たせない**: すべての分岐・移動・振り返りをショートカット（`⌘B`/`Ctrl+B`, `Esc`, `Alt+←`, `⌘G`/`Ctrl+G`）と自然なクリックで完結させる。

---

## 3. 確定技術スタック

- **フロントエンド**: TanStack Start（React / TypeScript）→ 本番: Cloudflare（Pages / Workers）
- **バックエンド API**: Go（`net/http` or `chi` + `pgx`）→ 本番: GCP Cloud Run（最小インスタンス 0）
- **データベース**: PostgreSQL → ローカル: Docker（`compose.yaml`）、本番: Neon（Scale-to-Zero・RLS 利用可）
- **認証**: Clerk（Passkey + Google OAuth / メールリンク併用）
- **インフラ**: Terraform（`infra/`）で Cloudflare / GCP Cloud Run / Secret Manager / Neon を管理

---

## 4. アーキテクチャ・セキュリティの不変ルール

- **認証の完全委託**: 自前 DB にパスワードハッシュ、`sessions`、`passkeys`、メールや表示名等のプロフィールを持たない。
- **自前 `users.id` を 1 枚挟む**: アプリテーブル（`pages` / `memos` / `memo_tags`）には推測不能な自前 ID（ULID / UUIDv7）を使い、Clerk ID は `auth_identities` のみに置く。
- **クライアントから `user_id` を受け取らない**: すべての業務 API は認証ミドルウェアで検証済みの `ctx.UserID` のみを使用する。
- **多層防御によるユーザー隔離**:
  1. 全アプリテーブルに `user_id` と複合外部キー `(user_id, page_id)` / `(user_id, parent_id)` / `(user_id, memo_id)` を張る。
  2. DB アクセスは `userId` 束縛リポジトリ（`NewUserRepo(db, userID)`）経由に限定する。
  3. 複数テーブルに跨る操作（メモ保存＋アンカー補正＋`memo_tags` 同期、ページ作成＋`root` 作成、`root` 再定義 Promote）は必ず `BeginTx` で原子的に実行する。
  4. IDOR 対策として、他ユーザーの ID へのアクセスも `403` ではなく一律 **`404 Not Found`** を返す。
- **時刻型**: Unix ms を使うカラムは 32bit `INTEGER` ではなく **`BIGINT`**（または `TIMESTAMPTZ`）を使う。
- **フロント側の隔離**: ローカルストレージ等を使う場合は `btw_memo:${userId}:...` で名前空間化し、サインアウト時に TanStack Query キャッシュとローカル状態を全消去する。

---

## 5. 開発の進め方（ロードマップ方針）

- **1 フェーズ ＝ 1 つの関心事だけ足す**: 指示されたフェーズの範囲を超えて、後続フェーズの機能（認証・タグ・グラフ等）を先取り実装しない。
- **認証は Phase 7 まで後回し**: Phase 1〜6 は Go 側の固定ダミーユーザーミドルウェア（`user_id = "u_dev"`）で実装し、Phase 7 で Clerk JWT 検証（＋JIT プロビジョニング・`user.deleted` Webhook）へ差し替える。
- **毎フェーズ「動く状態（Done 条件）」で区切る**: `BTW_MEMO_DESIGN.md` §8.2 の確認条件を満たす最小構成を確実に仕上げる。

---

## 6. Git 運用ルール（作業開始時のブランチ作成）

- 新しく作業を開始するとき（実装・修正・ドキュメント変更など）は、`main` 上で直接作業せず、**必ず `origin/main` の最新を取得してから新しいブランチを切って着手する**。
  ```bash
  git fetch origin
  git switch -c <branch-name> origin/main
  ```
- worktree を新規作成して作業する場合は、`main` をチェックアウトせずに `origin/main` から直接ブランチ付きで作成する。
  ```bash
  git fetch origin
  git worktree add -b <branch-name> <path> origin/main
  ```
- すでに進行中の作業ブランチ（または専用ブランチで開かれた worktree）を引き継ぐ場合は、そのまま該当ブランチで作業する。
- 作業ツリーに未コミットの変更が残っている場合は、勝手に破棄・リセットせず状態を確認する。
