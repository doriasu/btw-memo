# btw-memo 設計・実装仕様書（統合版）

> **本書について**: 仕様検討ドキュメント（機能仕様・ユーザー隔離／認証設計・実装ロードマップ）を、別ディレクトリへ持ち出してそのまま開発を進められるよう単一ファイルに統合した設計書です。  
> 初期検討時の Cloudflare Workers / D1 案を含んでいた認証・隔離設計も、確定技術スタック（**TanStack Start ＋ Go ＋ PostgreSQL [Neon] ＋ Clerk ＋ Terraform**）に整合させて反映しています。

---

## 目次

1. [コンセプト](#1-コンセプト)
2. [設計原則（やること・やらないこと）](#2-設計原則やることやらないこと)
3. [画面構成と機能仕様](#3-画面構成と機能仕様)
4. [キーボード操作一覧](#4-キーボード操作一覧)
5. [技術スタックとアーキテクチャ](#5-技術スタックとアーキテクチャ)
6. [データモデル・DB スキーマ設計](#6-データモデルdb-スキーマ設計)
7. [ユーザー隔離・認証・セキュリティ設計](#7-ユーザー隔離認証セキュリティ設計)
8. [実装ロードマップ](#8-実装ロードマップ)
9. [今後の拡張候補](#9-今後の拡張候補)

---

## 1. コンセプト

AI ツールの `/btw` 機能に着想を得た、**普段通りに自由にメモを書きながら、メインの思考を汚さずに一瞬で横へ脱線（分岐）して戻れる** Web メモアプリケーション。

思考には「縦の文脈（どこから脱線したか）」と「横の連想（別々の脱線で同じテーマに触れた）」の 2 軸がある。`btw-memo` は **コマンドレスな Git 的分岐（縦）** と **Scrapbox 風インライン `#タグ`（横）** を、普通のメモ帳と同じ軽快な書き心地の上に統合する。

---

## 2. 設計原則（やること・やらないこと）

| 観点 | 方針 | 理由 |
| :--- | :--- | :--- |
| **紙の質感（体験）** | 物質的な紙の見た目ではなく、**体験としての紙の気楽さ**を再現する | 書き始めの儀式（ファイル名・ブランチ名・フォルダ選択）をなくし、一方向に縛られず思考を横に逃がせるようにする |
| **書き心地** | **1ページ ＝ 行ブロック（1行＝1ブロック、Markdown 平文）の自由メモ** | 見た目上の重たいブロック枠を強制せず、改行・箇条書き・コピペ・Undo のリズムを保ちつつ、データ上は行ブロック単位（改行 `\n` 区切り）で `btw` を安全に紐づけられるようにする |
| **空間設計** | **無限キャンバス（FigJam 等）にはしない** | ズーム・パン・自由配置はあとから読み返しにくく迷子になりやすいため、常に固定スケールの 2 ペインに収める |
| **ページ管理** | **複数ページをフラットに並べる（フォルダ階層なし）** | メモ帳を使い分ける感覚でページを分けつつ、フォルダ整理の手間と実装コストを避ける。先頭ブロックの 1 行目をそのままタイトルにする |
| **文脈の保持** | **`btw` を開いても親のメモを flush（非表示化）しない** | 人は直前の内容を記憶し続けられないため、左ペインに元のメモを見せたまま右ペインで脱線できるようにする |
| **ブランチ構造** | **merge なしの純粋な分岐ツリー（木構造）** | メモに統合の義務はない。脱線したまま放置しても、脱線先が本題になってもよい。可視化グラフも交差線なく綺麗になる |
| **独立ページ化** | **任意の `btw` やブロック群を独立ページとして切り出せる** | 脱線先が大きく育ったとき、元の思考の文脈を壊さず新しい独立ページ（clone 方式）として切り出せる |
| **横断リンク** | **Scrapbox 風インライン `#タグ`（全ページ横断）** | merge やフォルダ管理なしで、異なるページ・異なる `btw` 枝どうしを連想的に横断・発見できるようにする |
| **操作体系** | **Git コマンドを一切打たせない** | すべての分岐・移動・振り返りを、キーボードショートカットと自然なクリック操作だけで完結させる |

---

## 3. 画面構成と機能仕様

### 3.1 トップバー（共通）
- **パンくずリスト（祖先パス）**: `root › 親メモ › 現在の btw` のように階層を表示。任意の位置をクリックして即座にジャンプ可能。
- **モード切替**: `書く` ⇔ `グラフ可視化`（`⌘G` / `Ctrl+G`）。総 `btw` 数のバッジを表示。
- **ユーティリティ**:
  - 自動保存状態インジケータ（保存済み／保存中）
  - `MDコピー`: ツリー全体を見出し階層付きの Markdown としてクリップボードへコピー
  - ユーザーアカウントメニュー（`<UserButton />` 等）

### 3.2 書くモード（Write Mode / 2ペイン・スライドUI）
画面は原則 **左ペイン（親メモ）** と **右ペイン（現在の `btw` / 関連表示）** の 2 列で構成される（`lg` 未満の狭い画面では 1 ペイン切替＋上部の親メモ文脈バーで文脈を維持する。詳細は [§3.5 レスポンシブ設計仕様](#35-レスポンシブ設計仕様pc主軸スマホ実用対応) を参照）。

#### エディタ体験（左右共通）
- 1 枚のページは順序付き行ブロック（`blocks`、改行 `\n` 1 回＝1 ブロックの Markdown 互換平文。`blocks.join('\n')` で空行含め 100% 可逆復元）で構成し、見た目上のブロック枠を強制しない自然な書き心地を維持する（Phase 2〜3 の UI 実装時に `<textarea>` ＋透明 backdrop 等でキャレットずれのない描画を行う）。
- `Enter`、空行、箇条書き、複数行選択、コピペ、IME 変換、`⌘Z`（Undo）が OS 標準通りに動作する。
- 本文中で **`btw` の分岐元になった行ブロック** は控えめなマーカー／バッジでハイライトされ、**インライン `#タグ`** は淡いタグ背景でハイライトされる。
- `btw` の分岐起点は **行ブロック単位（`parent_block_id`）** で紐づけるため、文字オフセット補正の複雑さを排除しつつ、親ブロック削除時も `parent_block_id` を `NULL` 化するだけで `parent_page_id` と分岐時の引用スナップショット（`anchor_quote`）を維持できる。

#### `btw` の分岐とスライド挙動
1. **分岐の開始**:
   - テキストをドラッグ選択して出るフローティングメニュー **`+ btw に分岐`**、または任意の箇所で **`⌘B` / `Ctrl+B`**（テキスト未選択時はカーソル行全体をアンカー化）、もしくはペイン右上の **`+ btw`** ボタン。
2. **左ペインから `btw` した場合**:
   - 左ペインの元メモはそのまま残り、アンカー箇所が強調ハイライトされる。
   - アンカー箇所と右ペインの間が破線カーブ（SVG コネクタ）で視覚的に接続され、右ペインに新しい自由メモが開く。
3. **右ペインからさらに `btw` した場合（脱線の脱線）**:
   - 無限に横へ増やさず、**現在の右ペインが左ペインへスライドして新しい親になり**、右ペインに新しい `btw` メモが開く。
4. **親へ戻る**:
   - `Esc` で右ペインから左ペインの分岐元へフォーカス復帰。左ペインでもう一度 `Esc`（または `Alt + ←` / `← 親へ` / パンくず）で 1 段上の階層へスライドして戻る。

#### 右ペインの 3 つの状態
1. **アクティブな `btw` メモ編集**:
   - 分岐元の引用表示（クリックで左メモのアンカー箇所へフォーカス）、`+ さらにbtw`、`独立ページにする`（clone 方式）、`削除`（配下に子がある場合は確認ダイアログ）、`一覧へ` を備える。
2. **`#タグ` 関連メモ一覧（Scrapbox 風横断ビュー）**:
   - 本文中の `#タグ` クリック時のフローティングメニュー、メモ下部のタグチップ、または余白一覧のタグをクリックすると、**左ペインを消さずに右ペインへそのタグを含む全メモ一覧**を表示。
   - 各カードに「ページ名 › ブランチパス」・本文プレビュー・他タグを表示し、カードクリックでそのブランチへ移動（別ページの `btw` へも 1 クリックで遷移）、別タグクリックで連想ホップ、「グラフで見る」でタグ絞り込みグラフへ遷移できる。
3. **余白一覧（`btw` もタグも未選択時）**:
   - 「このメモからの `btw` 一覧」（カードホバーで左メモ内のアンカー箇所を強調）と、「すべての `#タグ` 一覧（件数付き）」を表示。

#### Scrapbox 風インライン `#タグ` 仕様
- **記法**: 行頭または空白（半角／全角スペース・改行）の直後に `#`＋非空白文字列（例: `#DB`、`#UI`、`#あとで確認`）。
- **誤爆防止**: Markdown の見出し（`# 見出し`）、URL フラグメント（`https://example.com#sec`）、直後の句読点・括弧（`#UI。`、`#DB、`）は適切に除外・分離する。
- **補完**: `#` を打ち始めると既存タグから候補バーを表示。**`Tab`** またはクリックで即補完（`Enter` は奪わない）。
- **メモ下部トレイ**: 現在のメモに含まれる `#タグ` と、現在のメモから生えている `btw` チップをリアルタイムに一覧表示。

### 3.3 グラフ可視化モード（Graph Mode / Git 路線図ビュー）
- 各メモ（ブランチ）をカードとして並べ、左側の SVG レーンで分岐構造を Git グラフ風に描画。
- **並び順の切替**:
  - **構造順（Tree）**: 深さ優先探索（DFS）で `lane = depth` とし、交差線ゼロで階層と引用元（`↳ 「…」から分岐`）を明快に表示。
  - **時系列順（Timeline）**: メモ作成日時（`createdAt`）順に並べ、思考がどのタイミングで分岐したかを追跡可能。
- **タグ強調バー**: ページ内メモの `#タグ` を上部に一覧表示。タグを選ぶと該当メモがツリー全体で強調され、他のメモは薄く表示される。
- **系譜ハイライト＆ジャンプ**: 任意のカードにホバーするとルートまでの思考の道筋（ノードと辺）がハイライトされ、クリックするとそのメモが開いた状態で「書くモード」へ遷移する。

### 3.4 複数ページ管理と独立ページ化（clone 方式）
- **すべてのページを対等な `pages` として統一管理**:
  - トップレベルページも `btw` 分岐先も、データモデル上はすべて 1 枚の `page`（行ブロックの集合体）として扱い、親子関係だけを `btw_links` で表現する。
  - 左端に開閉可能なフラットなトップレベルページ一覧（`btw_links.child_page_id` に登場しない `pages` をピン留め優先＋更新日時順に表示）。フォルダや階層は作らない。
  - 新規作成時はタイトル入力を求めず即書き始められ、先頭ブロックの 1 行目をページタイトルとして表示する。
  - グラフ可視化は原則 1 つのトップレベルページ配下のツリー単位で描画し、思考ツリーが肥大化・混線しないように保つ。
- **全ページ横断 `#タグ`**:
  - `#タグ` の補完・関連ページ一覧・ホップは **すべてのページを横断** して機能する（`btw` 作成時に親ページのタグは複製しない）。
  - 関連カードには「トップレベルページ名 › ブランチパス」を表示し、別ページの特定 `btw` へも 1 クリックで移動できる。
- **`btw` からの独立ページ化（clone 方式）**:
  - 任意の `btw` ページ（または選択ブロック群）から、対象ブロックを新しい `block_id` で複製（clone）して新しいトップレベル `page` を作成できる。
  - 元の思考の文脈（元の `btw` 枝）を壊さずに切り出せるため、由来管理用の専用カラムも不要になる。なお、親ページ削除時は `btw_links` のみを削除し、子 `btw` ページ本体は誤削除防止のため独立ページとして残す。

### 3.5 レスポンシブ設計仕様（PC主軸＋スマホ実用対応）
PC（`lg` 以上）での 2 ペイン・スライド体験を主軸としつつ、スマホ（375px〜）やタブレットでも閲覧・自由メモ執筆・`btw` 分岐・`#タグ` 横断・グラフ閲覧をストレスなく完結できるレスポンシブ設計とする。ブレークポイントは Tailwind CSS v4 標準値（`sm: 640px` / `md: 768px` / `lg: 1024px` / `xl: 1280px`）を使用する。

#### 画面幅ごとのレイアウト構成
| レンジ | 画面幅（Tailwind） | 想定端末 | 書くモード | 左ページ一覧サイドバー | SVG コネクタ |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Narrow** | `< 1024px`（デフォルト） | スマホ（375px〜）・タブレット縦 | **1ペイン全幅切替**＋右ペイン表示時は上部に **親メモ文脈バー** を常設 | オーバーレイ・ドロワー（背景タップ / ページ選択 / `Esc` で閉じる） | 非表示 |
| **Desktop** | `1024px〜1279px`（`lg:`） | 小型ノート PC・タブレット横 | **2ペイン横並び**（左＝親メモ / 右＝`btw`・`#タグ`・余白） | オーバーレイ・ドロワー（2ペインの執筆幅を優先） | 表示 |
| **Wide** | `1280px〜`（`xl:`） | デスクトップ PC・大画面ノート | **2ペイン横並び**（超ワイド画面では本文が横伸びしすぎない最大幅を維持） | **常設（プッシュ開閉）** | 表示 |

#### 狭い画面（`< lg`）での詳細挙動
- **書くモードの 1 ペイン切替と親メモ文脈バー**:
  - 初期状態（`btw`・`#タグ` 未選択時）は親メモを全幅で表示し、ヘッダまたはメモ下部トレイから「このメモの `btw` / `#タグ` 一覧（余白）」へ切り替えられる。
  - `btw` メモ編集中はペイン上部に **親メモ文脈バー**（`← 親メモへ` ボタン＋分岐元アンカーの抜粋引用 1〜2 行）を常設し、親メモの文脈を切らさずワンタップで分岐元へ戻れるようにする。
  - `#タグ` 関連一覧・余白一覧を表示している間も同様に、上部に「`← メモへ戻る` ＋ 現在の親メモ 1 行目タイトル」を表示する。
- **トップバー（§3.1）**:
  - 全幅で 1 行固定とし、`< md` ではパンくずを末尾優先で短縮（`… › 親 › 現在`）する。
  - `MDコピー` などの副次操作は `< md` ではアイコン化またはオーバーフローメニュー（`⋯`）へ収め、左端にサイドバー開閉トグルを配置する。
- **エディタとタッチ操作**:
  - `<textarea>` と backdrop のスタイルメトリクス（フォント・サイズ・行間・`padding`・折り返し）を全ブレークポイントで完全一致させ、`< lg` の `<textarea>` / `<input>` は iOS Safari の自動ズーム防止のため **`16px` 以上（`text-base`）** とする。
  - 画面高さは **`100dvh`（`h-dvh`）** を基準とし、仮想キーボード表示やアドレスバー伸縮に対応させる。
  - モバイルのネイティブ選択メニューとの競合を避けるため、テキスト選択ポップオーバーに依存せず、ペインヘッダ等の **`+ btw` ボタン**（選択範囲またはカーソル行から分岐）で常に分岐可能にする。`#タグ` 補完候補もタップ確定できる位置に収める。
  - ホバー前提の操作ボタン（削除・独立ページ化など）は設けず、タッチ端末でも常にアクセス可能（目安 **44×44px** 相当のタップ領域）にする。
- **グラフ可視化モード（§3.3）**:
  - `< md` では上部の `#タグ` 強調フィルタバーを横スクロール可能とし、左側 SVG レーンのインデント幅をコンパクト化してカード本文の視認性を保つ。

---

## 4. キーボード操作一覧

| 操作 | 場所・条件 | 挙動 |
| :--- | :--- | :--- |
| `Enter` / `⌘Z` 等 | エディタ内 | 標準のテキスト編集として動作 |
| `Cmd + B` / `Ctrl + B` | エディタ内 | 選択テキスト（未選択時はカーソル行）から `btw` を分岐 |
| `Tab` | `#` タグ候補表示中 | 先頭の既存タグ候補を補完 |
| `Esc` | タグ候補表示中 | 候補バーを閉じる |
| `Esc` | 右ペイン（書くモード） | 左ペインの分岐元アンカーへフォーカス復帰 |
| `Esc` | 左ペイン（書くモード） | 1 段上の親へ戻る（ルート直下なら右ペインを余白一覧へ） |
| `Esc` | グラフ可視化モード | 書くモードへ戻る |
| `Alt + ←` | 書くモード | 1 段上の親階層へスライドして戻る |
| `Cmd + G` / `Ctrl + G` | 全体 | 書くモード ⇔ グラフ可視化モードの切替 |

---

## 5. 技術スタックとアーキテクチャ

### 5.1 確定技術スタック

| 役割 | 採用技術 | 備考 |
| :--- | :--- | :--- |
| **フロントエンド** | TanStack Start（React / TypeScript / Tailwind CSS v4） | 本番は Cloudflare（Pages / Workers）配信 |
| **バックエンド API** | Go（`net/http` or `chi` ＋ `pgx/v5` ＋ `goose` ＋ `sqlc`） | 本番は GCP Cloud Run（最小インスタンス 0）。マイグレーションは `goose`、型安全クエリ生成は `sqlc` |
| **API 契約・型同期** | OpenAPI 3.0（`api/openapi.yaml`）＋ `oapi-codegen` ＋ `openapi-typescript` / `openapi-fetch` | スキーマ駆動開発（`api/openapi.yaml` を正として `make gen-api` で Go / TS 型を一括生成） |
| **データベース** | PostgreSQL 17 | ローカルは Docker（`compose.yaml`）、本番は **Neon**（無料枠・Scale-to-Zero・RLS 利用可） |
| **認証** | Clerk | Passkey ＋ Google OAuth / メールリンク併用（設定はダッシュボード管理、キーは Secret Manager） |
| **インフラ管理** | Terraform（`infra/`） | Cloudflare / GCP Cloud Run / Secret Manager / Neon をコード管理 |

### 5.2 レイヤー別の役割分担と重要ルール

「認証情報のメンテナンスを自前でやりたくない」「Passkey も使いたい」「ブロック保存や独立ページ化（clone）・タグ同期のトランザクションは安全に扱いたい」という要件から、役割を明確に分離する。

| レイヤー | 担当 | 管理するもの |
| :--- | :--- | :--- |
| **認証・アカウント管理** | **Clerk（完全委託）** | ログイン／サインアップ UI、Passkey（WebAuthn）、Google OAuth、メールリンク、セッション発行・更新、MFA、不正アクセス対策 |
| **アプリ API / トランザクション** | **Go API（Cloud Run）** | Clerk JWT の検証、`clerk_user_id → 自前 user_id` 解決、ブロック差分同期・独立ページ化（clone）・タグ同期の原子的トランザクション（`BeginTx`）、Webhook 受信 |
| **アプリデータ永続化** | **PostgreSQL（Neon / Docker）** | 自前 `users` / `auth_identities`（紐づけのみ）と、`pages` / `blocks` / `btw_links` / `page_tags`、複合外部キー制約、RLS |

#### 設計上の重要ルール
- **スキーマ駆動開発を徹底する**: HTTP API は `api/openapi.yaml` を唯一の正として `make gen-api` で Go / TS 型を生成し、DB は `backend/db/migrations/` ＋ `backend/db/queries/` を起点に `make db-migrate` / `make sqlc` で同期する。実装より先にスキーマを更新し、手書き DTO の二重管理を作らない。
- **自前 DB に認証の機密情報を持たない**: パスワードハッシュ、`sessions` テーブル、`passkeys` テーブルは一切作らない。メールアドレスや表示名・アイコンも基本的に Clerk 側（フロントの Clerk SDK / JWT）を正とし、自前 DB には持たない（二重管理・同期ズレを防ぐ）。
- **自前の `users.id`（UUIDv7）を 1 枚挟む**: `pages.user_id` や `blocks.user_id` に Clerk の ID（`user_2xxx...`）を直接書かない。将来 Clerk から別認証（Auth0 / Firebase / Better Auth 等）へ移行したくなっても、メモデータ側の `user_id` を一切書き換えずに済む。
- **Passkey 単体にしない**: Passkey はベンダー間エクスポート不可＋端末紛失時の詰みリスクがあるため、Clerk 側で **Passkey ＋ Google OAuth（またはメールリンク）** を併用する。

### 5.3 想定ディレクトリ構成（モノレポ案）

```text
btw-memo/
├── Makefile            # make dev / make gen-api / make sqlc 等の共通タスク
├── compose.yaml        # ローカル開発用 PostgreSQL
├── api/
│   └── openapi.yaml    # OpenAPI 3.0 スキーマ（Go / TS 型自動生成の正）
├── infra/              # Terraform（Cloudflare / GCP Cloud Run / Secret Manager / Neon）
│   └── environments/
│       └── prod/
├── backend/            # Go API サーバ（net/http or chi + pgx/v5 + goose + sqlc）
│   ├── sqlc.yaml       # sqlc 設定（UUIDv7 / time.Time マッピング）
│   ├── oapi-codegen.yaml # OpenAPI → Go DTO 型生成設定
│   ├── cmd/
│   │   ├── server/
│   │   └── migrate/    # goose マイグレーション実行 CLI
│   ├── db/
│   │   ├── migrations/ # goose 連番 SQL（//go:embed でテスト共用）
│   │   ├── queries/    # sqlc 用の手書き SQL クエリ
│   │   └── schema.sql  # pg_dump --schema-only の最新スナップショット
│   ├── internal/
│   │   ├── auth/       # ダミーミドルウェア → Phase 7 で Clerk JWT 検証に差し替え
│   │   ├── db/         # Postgres 接続・goose 実行・sqlcgen（自動生成）
│   │   ├── repo/       # userId 束縛リポジトリ層（sqlcgen を薄くラップ）
│   │   └── handler/    # HTTP ハンドラ（apigen/ 配下に OpenAPI 生成型）
│   └── Dockerfile
└── frontend/           # TanStack Start (React + TypeScript)
    └── src/
        ├── routes/
        ├── components/
        └── lib/        # API クライアント（api/schema.gen.ts + openapi-fetch）・タグ抽出など
```

> **PostgreSQL の利点**: ローカルは `compose.yaml` の Postgres、本番は Neon に接続先 URL（`DATABASE_URL`）を切り替えるだけで同一 SQL・標準 `BeginTx`・RLS がそのまま動く（将来 VM や Cloud SQL へ移すのも接続文字列の変更のみ）。

---

## 6. データモデル・DB スキーマ設計

詳細な論理設計・物理設計の経緯とインデックス・制約意図は [docs/phase1-db-logical-design.md](./docs/phase1-db-logical-design.md) および [docs/phase1-db-physical-design.md](./docs/phase1-db-physical-design.md) を参照。

### 6.1 本番 DB スキーマ（PostgreSQL 17 ＋ `goose` ＋ `sqlc`）

設計ポイント：
1. **統一 `pages` ＋ 独立 `blocks` ＋ 分岐エッジ `btw_links`**: トップレベルページも `btw` 先もすべて `pages` として扱い、行ブロック（1行＝1ブロック）を `blocks`（`position INTEGER`）、分岐関係のみを `btw_links` に分離する。
2. **型規約**: 主キー ID は **`UUID`（UUIDv7、Go 側採番）**、時刻は **`TIMESTAMPTZ`** を統一採用する。
3. **多層ユーザー隔離**: 全アプリテーブルに `user_id UUID NOT NULL` を持たせ、複合外部キー `(user_id, page_id)` / `(user_id, parent_page_id, parent_block_id)` でユーザー跨ぎ参照を DB 制約レベルで遮断する。
4. **増分マイグレーション方針**: Phase 1 では最小 3 テーブル（`users` / `pages` / `blocks`）を `00001_init.sql` で作成し、Phase 3（`btw_links`）・Phase 4（`page_tags`）・Phase 7（`auth_identities`）で順に `goose` マイグレーションを追加する。

```sql
-- ============================================================
-- Phase 1: 00001_init.sql（最小 3 テーブル）
-- ============================================================

-- 自前の内部ユーザー（アプリのすべてのデータはこの id に紐づく）
CREATE TABLE users (
    id         UUID        PRIMARY KEY, -- UUIDv7（Go 側採番）
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ページ（トップレベルページも btw 先もすべて対等な 1 枚のページ）
CREATE TABLE pages (
    id         UUID        PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    pinned     BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_pages_user_id_id UNIQUE (user_id, id)
);
CREATE INDEX idx_pages_user_list
    ON pages (user_id, pinned DESC, updated_at DESC, id DESC);

-- ページを構成する行ブロック（1行＝1ブロック、Markdown 互換平文）
CREATE TABLE blocks (
    id         UUID        PRIMARY KEY,
    user_id    UUID        NOT NULL,
    page_id    UUID        NOT NULL,
    position   INTEGER     NOT NULL,
    text       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_blocks_position_non_negative CHECK (position >= 0),
    CONSTRAINT fk_blocks_page
        FOREIGN KEY (user_id, page_id) REFERENCES pages (user_id, id) ON DELETE CASCADE,
    CONSTRAINT uq_blocks_user_page_id UNIQUE (user_id, page_id, id),
    CONSTRAINT uq_blocks_user_page_position
        UNIQUE (user_id, page_id, position) DEFERRABLE INITIALLY IMMEDIATE
);

-- ============================================================
-- Phase 3: 00002_create_btw_links.sql（分岐エッジ）
-- ============================================================
CREATE TABLE btw_links (
    id              UUID        PRIMARY KEY,
    user_id         UUID        NOT NULL,
    parent_page_id  UUID        NOT NULL,
    parent_block_id UUID,
    child_page_id   UUID        NOT NULL,
    anchor_quote    TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_btw_links_no_self_loop CHECK (parent_page_id <> child_page_id),
    CONSTRAINT uq_btw_links_user_child_page UNIQUE (user_id, child_page_id),
    -- 親ページ削除時はリンクのみ削除し、子 btw ページ本体は独立ページとして残す
    CONSTRAINT fk_btw_links_parent_page
        FOREIGN KEY (user_id, parent_page_id) REFERENCES pages (user_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_btw_links_child_page
        FOREIGN KEY (user_id, child_page_id) REFERENCES pages (user_id, id) ON DELETE CASCADE,
    -- 親ブロック削除時は parent_block_id のみ NULL 化（PostgreSQL 15+ 列指定 SET NULL）
    CONSTRAINT fk_btw_links_parent_block
        FOREIGN KEY (user_id, parent_page_id, parent_block_id)
        REFERENCES blocks (user_id, page_id, id) ON DELETE SET NULL (parent_block_id)
);
CREATE INDEX idx_btw_links_user_parent_page
    ON btw_links (user_id, parent_page_id, created_at ASC, id ASC);
CREATE INDEX idx_btw_links_user_parent_block
    ON btw_links (user_id, parent_page_id, parent_block_id)
    WHERE parent_block_id IS NOT NULL;

-- ============================================================
-- Phase 4: 00003_create_page_tags.sql（全ページ横断 #タグ索引）
-- ============================================================
CREATE TABLE page_tags (
    user_id UUID NOT NULL,
    page_id UUID NOT NULL,
    tag     TEXT NOT NULL,
    PRIMARY KEY (user_id, page_id, tag),
    CONSTRAINT chk_page_tags_tag_normalized
        CHECK (
            length(tag) > 0
            AND tag = btrim(tag)
            AND tag !~ E'[[:space:]\u3000]'
            AND left(tag, 1) <> '#'
        ),
    CONSTRAINT fk_page_tags_page
        FOREIGN KEY (user_id, page_id) REFERENCES pages (user_id, id) ON DELETE CASCADE
);
CREATE INDEX idx_page_tags_user_tag ON page_tags (user_id, tag, page_id);

-- ============================================================
-- Phase 7: 00004_create_auth_identities.sql（外部認証紐づけ）
-- ============================================================
CREATE TABLE auth_identities (
    id               UUID        PRIMARY KEY,
    user_id          UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider         TEXT        NOT NULL, -- 例: 'clerk'
    provider_user_id TEXT        NOT NULL, -- Clerk の userId (例: 'user_2abc...')
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_auth_identities_provider_valid
        CHECK (length(provider) > 0 AND provider = btrim(provider)),
    CONSTRAINT chk_auth_identities_provider_user_id_valid
        CHECK (length(provider_user_id) > 0 AND provider_user_id = btrim(provider_user_id)),
    CONSTRAINT uq_auth_identities_provider_user UNIQUE (provider, provider_user_id)
);
CREATE INDEX idx_auth_identities_user_id ON auth_identities (user_id);
```

### 6.2 独立ページ化（clone 方式）のデータ操作

1 トランザクション内で以下を実行する：

1. コピー元ページ（または指定ブロック群。明示指定時の空配列 `[]` は `400`）がログインユーザー（`user_id = $1`）所有であることを検証し、対象ブロックを `position ASC` で取得する。
2. 新しいトップレベル `pages` レコードを UUIDv7 で作成する（`btw_links` には登録しない）。
3. 取得したブロック群を新しい UUIDv7 と `position = 0..N-1` で新 `page_id` 配下の `blocks` として複製（clone）する。
4. 複製後のブロック本文から `#タグ` を抽出し、新ページの `page_tags` を同期する（Phase 4 以降）。

> 将来的に「複製ではなく元の `btw` 枝そのものを切り離してトップレベル化（移動）」したくなった場合も、該当 `btw_links` レコードを 1 行削除するだけで対応可能。

### 6.3 （参考）プロトタイプ時のクライアント状態モデル

プロトタイプで検証した 1 ページ分のフロントエンド状態構造（`window.sessionStorage` キー `btw_memo_state_v2`）。UI 状態表現の参考用であり、**実装のデータモデルは [§6.1 本番 DB スキーマ](#61-本番-db-スキーマpostgresql-17--goose--sqlc)（`pages` / `blocks` / `btw_links` / `TIMESTAMPTZ`）を正とする**（`memos`・`anchorStart`・`anchorEnd` は旧案）：

```json
{
  "version": 2,
  "nextColorIndex": 4,
  "rootId": "m_root",
  "memos": {
    "m_root": {
      "id": "m_root",
      "parentId": null,
      "anchorStart": null,
      "anchorEnd": null,
      "anchorQuote": null,
      "text": "自由に書いたメモ本文… #UI",
      "colorIndex": 0,
      "createdAt": 1700000000000,
      "updatedAt": 1700000000000
    },
    "m_storage": {
      "id": "m_storage",
      "parentId": "m_root",
      "anchorStart": 12,
      "anchorEnd": 24,
      "anchorQuote": "メモ本文…",
      "text": "ここから派生した btw メモ… #DB",
      "colorIndex": 1,
      "createdAt": 1700000005000,
      "updatedAt": 1700000005000
    }
  },
  "ui": {
    "mode": "write",
    "graphOrder": "tree",
    "leftMemoId": "m_root",
    "rightMemoId": "m_storage",
    "rightTag": null,
    "graphTag": null
  }
}
```

---

## 7. ユーザー隔離・認証・セキュリティ設計

### 7.1 Clerk ⇄ Go API ⇄ PostgreSQL の同期・ライフサイクル

#### 1. リクエスト認証フロー（Go ミドルウェア）
1. フロントエンドは `@clerk/tanstack-react-start` でログインし、セッショントークン（Bearer JWT）を付与して Go API を呼び出す。
2. Go ミドルウェアで `clerk-sdk-go/v2` を用いて Clerk の JWT を検証（公開鍵 JWKS でローカル検証できるため低レイテンシ）。
3. 検証済みの `sub`（`clerk_user_id`）から `auth_identities` を引き、自前の `user_id` を `context.Context` へセットする。
4. **クライアントから `user_id` は一切受け取らない。**

#### 2. 初回ログイン時のユーザー作成：JIT（Just-in-Time）プロビジョニング
Clerk の `user.created` Webhook だけに頼ると、サインアップ直後の初回 API リクエストと Webhook 到着が競合してエラーになりやすい。そのため **Go 認証ミドルウェア側での JIT 作成** を基本とする：

1. `SELECT user_id FROM auth_identities WHERE provider = 'clerk' AND provider_user_id = $1` を実行。
2. 見つからなければ、新しい自前 `user_id`（UUIDv7）を生成し、1 トランザクション内で `users` と `auth_identities` を作成する（同時リクエスト競合時は `UNIQUE (provider, provider_user_id)` 制約違反を捕捉して再 `SELECT` する冪等実装にする）。

#### 3. 退会・削除の同期：Clerk Webhook（`user.deleted`）
- Clerk の Webhook エンドポイント（例: `POST /api/webhooks/clerk`）を Go API に 1 本用意する。
- Svix 署名ヘッダを必ず検証した上で、`user.deleted` イベントを受け取ったら：
  - `auth_identities` から該当 `user_id` を特定し、`DELETE FROM users WHERE id = $1` を実行。
  - `ON DELETE CASCADE` により、該当ユーザーの `pages` / `blocks` / `btw_links` / `page_tags` が DB から一括で完全削除される。

### 7.2 多層防御とトランザクション設計

以下の 4 層でユーザー隔離とデータ整合性を担保する：

1. **認証ミドルウェア層**: すべての業務 API は認証ミドルウェアを通過し、検証済みの `ctx.UserID`（`uuid.UUID`）だけを受け取る。
2. **データアクセス層（Repository ラッパー）**: DB 呼び出しを `repo.NewUserRepo(pool, userID)` のように **`userId` 束縛済みのリポジトリ経由に限定**し、`sqlc` 生成クエリへ必ず `r.userID` を自動注入して `WHERE user_id = $1` の書き忘れを構造的に防ぐ。読み取り・書き込みは共通トランザクションヘルパー（`withTx` / `withPageWriteTx`）を経由させ、ロック順序と将来の RLS 注入箇所を 1 箇所に集約する。
3. **DB 制約 ＋ トランザクション（`BeginTx`）**:
   - 複合外部キー `(user_id, page_id)` / `(user_id, parent_page_id, parent_block_id)` により、他ユーザーのリソース参照を PostgreSQL エンジン側で拒否。
   - ページ配下を変更する全トランザクションは `withPageWriteTx` で最初に親 `pages` 行をロック（`UPDATE pages SET updated_at = now() ... RETURNING id`＝`FOR NO KEY UPDATE` 相当。削除時のみ `FOR UPDATE`）してから子テーブルを更新し、AB-BA デッドロックを防ぐ。
4. **PostgreSQL Row Level Security（RLS）**（Phase 8 で有効化）:
   - アプリデータ 4 テーブル（`pages` / `blocks` / `btw_links` / `page_tags`）を対象とし、トランザクション先頭で `SELECT set_config('app.current_user_id', $1, true)` を実行し、`user_id = NULLIF(current_setting('app.current_user_id', true), '')::uuid` の fail-closed ポリシー＋アプリ専用ロール（`NOSUPERUSER NOBYPASSRLS`）＋`FORCE ROW LEVEL SECURITY` を適用する（`users` / `auth_identities` は認証解決用のためテナント RLS 対象外）。

#### `btw-memo` 特有の境界チェックとトランザクション

| 操作 | 起きうる事故 | 防ぎ方 |
| :--- | :--- | :--- |
| **`btw` 新規作成** | 他人の `page_id` / `block_id` を親に指定 | 複合外部キー `(user_id, parent_page_id)` / `(user_id, parent_page_id, parent_block_id)` ＋ `WHERE user_id = $1` で拒否 |
| **ブロック保存＋位置正規化＋タグ同期** | 全削除＋再挿入による全 `btw` アンカー消失／未知 ID 混入による存在オラクル／デッドロック／0 ブロック化／`position` 不整合 | `withPageWriteTx` で親 `pages` を先にロックし、`N >= 1`・`position = 0..N-1`・未知の非 `null` ID 拒否・新規ブロックの Go 側 UUIDv7 採番を検証した上で **既存 `block.id` を維持する差分同期**（`SET CONSTRAINTS ... DEFERRED` 併用）と `page_tags` 差し替えを 1 トランザクションで実行 |
| **親ブロック削除** | 配下の `btw` ページが巻き添え削除／孤児化する | `ON DELETE SET NULL (parent_block_id)` でアンカー列だけ `NULL` 化し、`parent_page_id` と `anchor_quote` を維持 |
| **独立ページ化（clone）** | 途中失敗で一部ブロックだけ複製される／他人のブロックを複製する | `WHERE user_id = $1` 検証の上で新 `pages` 作成＋対象 `blocks` 複製＋`page_tags` 同期を 1 トランザクションで実行 |
| **`#タグ` 補完・関連ページ取得** | 他ユーザーのタグ名や件数が補完候補に漏れる | `page_tags` を必ず `WHERE user_id = $1` で絞る |
| **不正 ID へのアクセス（IDOR）** | 他人の ID か存在しない ID かを推測される | 推測不能な UUIDv7 を採用し、権限不一致時も `403` ではなく一律 `404 Not Found` を返す |

### 7.3 フロントエンド（ブラウザ側）の隔離

共有端末やアカウント切替時に、ローカルキャッシュ経由で前ユーザーのメモが見えないようにする：

1. **ストレージキーの名前空間化**: `sessionStorage` / `localStorage` / `IndexedDB` を併用する場合、キーに `userId` を含める（`btw_memo:${userId}:...`）。
2. **ログアウト時の完全消去**: Clerk のサインアウト検知時に、TanStack Query のキャッシュ・メモリ上の状態・該当ユーザーのローカルストレージをすべて破棄する。
3. **ゲスト（未ログイン）からの引き継ぎ（任意）**: 未ログインで書いた `btw_memo:guest:...` があれば、ログイン直後に 1 クリックで自アカウントへインポートし、完了後にゲスト領域を削除する。

---

## 8. 実装ロードマップ

### 8.1 認知負荷を上げないための 3 つのルール

1. **1 フェーズ ＝ 1 つの関心事だけ足す**
   - DB・認証・2ペイン・タグ・グラフを同時に作らない。
2. **認証（Clerk）はあえて後ろ（Phase 7）に回す**
   - Phase 1〜6 は Go 側に 10 行の「固定ダミーユーザー注入ミドルウェア（固定 UUIDv7：`01900000-0000-7000-8000-000000000001`）」だけ置いて開発する。
   - アプリ本体が動いてからミドルウェアを Clerk JWT 検証に差し替えるだけで済むため、序盤で認証設定に詰まらない。
3. **毎フェーズ「動く状態（`curl` やブラウザで確認できる状態）」で区切る**
   - 1 フェーズが終わるたびにコミットし、自分でコード全体が頭に入っている状態をキープする。

---

### 8.2 フェーズ別 実装手順

#### Phase 0: 骨格と疎通確認（最小の Hello World）
**ゴール**: `make dev` 一発で Postgres ＋ Go ＋ TanStack Start が立ち上がり、画面から API を 1 本叩ける状態を作る。

- [x] `compose.yaml`（ローカル PostgreSQL）と `Makefile`（`make dev`）を用意
- [x] `backend/` に Go プロジェクトを作成し、`GET /api/health`（`{"ok": true}`）を実装
- [x] `frontend/` に TanStack Start プロジェクトを作成し、開発用プロキシ（または CORS）で `/api/health` を呼んで表示
- **確認（Done）**: `make dev` で起動し、ブラウザに Go サーバからのレスポンスが表示される

---

#### Phase 1: DB 作成 ＋ Go の最小 CRUD（ダミーユーザー固定）
**ゴール**: `btw` なしの「普通の複数ページメモ帳」を支える最小バックエンドを `goose` ＋ `sqlc` 土台ごと作る。

- [x] `goose` ＋ `sqlc` 環境を整備（`mise.toml` に `sqlc` `1.28+` 追加、`backend/sqlc.yaml`、`backend/cmd/migrate`［`DIRECT_DATABASE_URL` 優先・未設定時 `DATABASE_URL` フォールバック］、`backend/internal/db/migrate.go`［`goose.NewProvider` ＋ `stdlib.OpenDBFromPool`］、`Makefile` に `db-migrate` / `sqlc` / テスト DB `btw_memo_test` 冪等作成＆分離）
- [x] `backend/db/migrations/00001_init.sql` に最小 3 テーブル（`users` / `pages` / `blocks`）を作成し、Docker 内 `pg_dump`（`\restrict` 除外＋一時ファイル経由置換）で `backend/db/schema.sql` をダンプ（[6.1 本番 DB スキーマ](#61-本番-db-スキーマpostgresql-17--goose--sqlc)）
- [x] Go にダミー認証ミドルウェアを追加（常に固定 UUIDv7 `01900000-0000-7000-8000-000000000001` を `ctx.UserID` へ注入、初回起動時に `users` へ冪等シード ※マイグレーション SQL には書かない）
- [x] `sqlc` 生成コード（`internal/db/sqlcgen`）を包む `userId` 束縛リポジトリ（`NewUserRepo(pool, userID)`、`withTx` / `withPageWriteTx` 共通ヘルパー付き）を作成
- [x] 最小 API 4 本を実装（1 ページ `N >= 1` ブロック不変条件・新規ブロック Go 側 UUIDv7 採番・未知 ID 拒否・ID 維持の差分同期を遵守）：
  - `GET /api/pages`（フラット一覧：ピン留め・更新順、先頭ブロックの先頭行からタイトル導出）
  - `POST /api/pages`（新ページ＋空の初期ブロック `position = 0` を 1 トランザクションで作成）
  - `GET /api/pages/:pageId`（ページ情報＋配下の `blocks` 一覧を `position ASC` で取得）
  - `PUT /api/pages/:pageId/blocks`（ページ内ブロック本文・並び順の差分保存＋`pages.updated_at` 更新）
- **確認（Done）**: `curl` でページ作成 → ブロック更新 → 一覧・詳細取得ができ、サーバ再起動してもデータが残る

---

#### Phase 2: TanStack Start で「普通の自由メモ帳」を動かす（まだ `btw` なし）
**ゴール**: まず「書きやすい複数ページメモ帳」としてストレスなく書ける状態を作る。

- [x] API クライアント（TanStack Query 推奨）を用意
- [x] 左端に開閉できるフラットなページ一覧（新規作成・切替・先頭ブロック 1 行目をタイトル表示）
- [x] メイン領域に自由執筆エディタ（デバウンス 400〜500ms で自動保存＋保存状態インジケータ）
- **確認（Done）**: 複数ページを行き来しながら普通にメモを書いてリロードしても復元される

---

#### Phase 3: `btw` 分岐と 2 ペイン・スライド UI（コア体験）
**ゴール**: `btw-memo` の核である「親を flush しない 2 ペイン・スライド」を完成させる。

- **Go 側**:
  - [ ] `backend/db/migrations/00002_create_btw_links.sql` を追加して `sqlc` 再生成
  - [ ] `POST /api/pages/:pageId/btw`（親ブロック `parent_block_id` と `anchor_quote` を受け取り、子 `page`＋初期 `block`＋`btw_links` を 1 トランザクションで作成）
  - [ ] `GET /api/pages` をトップレベルページ（`btw_links.child_page_id` に登場しないページ）絞り込みに拡張、`GET /api/pages/:pageId` に配下 `btw_links` を含める
  - [ ] `DELETE /api/pages/:pageId`（同一 Tx 内で `pages` を `FOR UPDATE` ロック → 先に `btw_links` を削除 → `pages` を削除し、子 `btw` ページ本体は独立ページとして残す）
- **フロント側**:
  - [ ] 分岐元行ブロックのハイライト／バッジ表示（横幅メトリクス不変）
  - [ ] ペインヘッダ等の `+ btw` ボタン ＆ `⌘B` / `Ctrl+B` ショートカット
  - [ ] 2 ペイン・スライド（右ペインからさらに `btw` で左へスライド、`Esc` / `Alt+←` / パンくずで戻る）
  - [ ] 左アンカーブロック ⇄ 右ペイン間の破線 SVG コネクタ
  - [ ] 右ペイン未選択時の「余白（このページからの `btw` 一覧）」
- **確認（Done）**: 元のメモを見失わずに何段でも `btw` を掘って戻れ、親ブロック削除時も子 `btw` が壊れない

---

#### Phase 4: Scrapbox 風インライン `#タグ`（全ページ横断）
**ゴール**: 異なるページ・異なる `btw` 枝どうしを `#タグ` で横に繋ぐ。

- **Go 側**:
  - [ ] `backend/db/migrations/00003_create_page_tags.sql` を追加して `sqlc` 再生成
  - [ ] ブロック保存トランザクション内でページ内全ブロック本文から `#タグ` を抽出し、`page_tags` を差分同期（`btw` 作成時に親タグは複製しない）
  - [ ] `GET /api/tags`（ログインユーザーの全ページ横断タグ一覧＋件数）
  - [ ] `GET /api/tags/:tag/pages`（指定タグを含む全ページ一覧＋ルート経路情報）
- **フロント側**:
  - [ ] インライン `#タグ` ハイライトを追加（見出し・URL・句読点の誤爆防止込み）
  - [ ] `#` 入力中の既存タグ補完バー（`Tab` で補完、`Enter` は奪わない）
  - [ ] 右ペインの 3 つ目の状態「`#タグ` 関連ページ一覧」を追加（左ペインを消さずに別ページの `btw` へホップ）
  - [ ] メモ下部トレイ（現在ページの `#タグ` ＆ 子 `btw` チップ）
- **確認（Done）**: ページ A とページ B の `btw` に同じ `#タグ` を書き、右ペイン経由で行き来できる

---

#### Phase 5: 独立ページ化（clone 方式）
**ゴール**: 育った `btw` や任意のブロック群を、元の文脈を壊さず新しい独立ページとして切り出せるようにする。

- **Go 側**:
  - [ ] `POST /api/pages/:pageId/clone`（任意で `block_ids` 指定可）を 1 トランザクションで実装：
    1. 対象ページ／ブロック群の `user_id` 所有権を検証し、`position ASC` で取得
    2. 新規トップレベル `pages` レコードを作成
    3. 対象 `blocks` を新 `block_id`・`position = 0..N-1` で複製し、`page_tags` を同期
- **フロント側**:
  - [ ] 右ペインの `btw` ヘッダに「独立ページにする」ボタンを追加し、実行後に新ページへ遷移
- **確認（Done）**: 2 階層目の `btw` を独立ページ化しても元の `btw` 枝が維持され、新しい独立ページがサイドバーに表示される

---

#### Phase 6: グラフ可視化モード（`⌘G`）
**ゴール**: 1 つのトップレベルページ配下の思考の分岐を Git 路線図として俯瞰・ジャンプできるようにする。

- **Go 側**: ルート配下サブツリー取得（PostgreSQL 14+ の `CYCLE` 句付き再帰 CTE で `pages` / `btw_links` / `page_tags` を取得する API、または `GET /api/pages/:pageId/tree`）
- **フロント側**:
  - [ ] 構造順（Tree：`lane = depth`）⇔ 時系列順（Timeline）切替
  - [ ] SVG 路線図・ホバー時のルート系譜ハイライト・クリックで書くモードへジャンプ
  - [ ] グラフ上部の `#タグ` 強調フィルタバー
- **確認（Done）**: `⌘G` で綺麗な分岐グラフが見え、任意のカードクリックでその文脈から書き再開できる

---

#### Phase 7: Clerk 認証の導入（ユーザー隔離の本実装）
**ゴール**: ダミーミドルウェアを Clerk に差し替え、Passkey ＋ Google/メール認証とユーザー完全隔離を有効化する。

- **Clerk 側設定**:
  - [ ] Clerk アプリを作成し、認証方式で **Passkey ＋ Google OAuth（またはメールリンク）** を有効化
- **フロント側**:
  - [ ] `@clerk/tanstack-react-start` を導入（サインイン UI・`<UserButton />`・ログアウト時の Query キャッシュ＆ローカルキャッシュ全消去）
  - [ ] Go API へのリクエストヘッダに Clerk の Bearer トークンを自動付与
- **Go 側**:
  - [ ] `backend/db/migrations/00004_create_auth_identities.sql` を追加して `sqlc` 再生成
  - [ ] Phase 1 のダミーミドルウェアを `clerk-sdk-go/v2` の JWT 検証ミドルウェアに差し替え
  - [ ] `clerk_user_id` から `auth_identities` を引き、未登録なら `users`＋`auth_identities` を作成する **JIT プロビジョニング** を実装
  - [ ] `POST /api/webhooks/clerk`（Svix 署名検証＋`user.deleted` で `DELETE FROM users`）を実装
- **確認（Done）**: 別々の 2 アカウントでログインし、ページ・`btw`・`#タグ`・直リンク ID が完全に隔離されている（他人の ID は `404`）

---

#### Phase 8: インフラ構築（Terraform）＆ 本番デプロイ
**ゴール**: `infra/` の Terraform で本番環境を再現可能に構築し、公開運用できる状態にする。

- [ ] `infra/` に Terraform を構成（State は R2 / GCS 等にリモート保存）
  - Cloudflare（DNS・TanStack Start の Pages / Workers）
  - GCP（Artifact Registry・Cloud Run［最小インスタンス 0］・Secret Manager）
  - Neon（PostgreSQL プロジェクト・ブランチ・Pooled `DATABASE_URL` / Direct `DIRECT_DATABASE_URL`・アプリ実行用 `NOSUPERUSER NOBYPASSRLS` ロール管理）
- [ ] `backend/Dockerfile` のマルチステージビルド化（軽量 Go バイナリイメージ）
- [ ] Clerk の本番キー／Webhook Secret を Secret Manager 経由で Cloud Run へ注入
- [ ] 仕上げ機能（任意）：ページのピン留め（`PATCH /api/pages/:pageId`）、Markdown エクスポート、PostgreSQL RLS ポリシーの有効化
- **確認（Done）**: `terraform apply` で本番環境が立ち上がり、独自ドメイン＋Passkey ログインで動作する

---

### 8.3 AI と一緒に進めるときのコツ
- 一度に「全部作って」と頼まず、**「今日は Phase 1 だけ」「まずは `00001_init.sql` と `GET/POST /api/pages` だけ」** のように 1 フェーズ（または半フェーズ）単位で進める。
- 各フェーズの終わりに **「変更したファイルとデータの流れを 5 行で説明して」** と確認しながら進めると、コードの全体像を見失わずに気持ちよく完走できる。

---

## 9. 今後の拡張候補

- **閲覧専用リンク共有**: 既存の `user_id` 隔離はそのまま維持し、`page_shares (token, user_id, page_id, expires_at)` テーブルを外付けして、公開読み取り専用エンドポイントだけ `token` で認可する。
- **全文検索**: 全ページ・全ブランチ横断のインクリメンタル検索（ヒット箇所の親文脈ごとジャンプ）。
- **Scrapbox 風リンクの拡張**: 必要に応じて `[ページ名]` ブラケット記法や、2 ホップ先の関連メモ表示。
- **JSON エクスポート／インポート**: バックアップ・別環境移行用。
- **オプションの AI 連携**: 特定の `btw` 枝だけ文脈（親メモ＋引用箇所）付きで AI に壁打ち・質問できる機能。
