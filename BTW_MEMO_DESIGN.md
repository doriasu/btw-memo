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
| **書き心地** | **1ブランチ ＝ 1枚の完全な自由テキストメモ** | 行ごとに Git ノードやブロック枠を強制すると、改行・箇条書き・複数行選択・Undo といった普通の書くリズムが壊れるため |
| **空間設計** | **無限キャンバス（FigJam 等）にはしない** | ズーム・パン・自由配置はあとから読み返しにくく迷子になりやすいため、常に固定スケールの 2 ペインに収める |
| **ページ管理** | **複数ページをフラットに並べる（フォルダ階層なし）** | メモ帳を使い分ける感覚でページを分けつつ、フォルダ整理の手間と実装コストを避ける。1行目をそのままタイトルにする |
| **文脈の保持** | **`btw` を開いても親のメモを flush（非表示化）しない** | 人は直前の内容を記憶し続けられないため、左ペインに元のメモを見せたまま右ペインで脱線できるようにする |
| **ブランチ構造** | **merge なしの純粋な分岐ツリー（木構造）** | メモに統合の義務はない。脱線したまま放置しても、脱線先が本題になってもよい。可視化グラフも交差線なく綺麗になる |
| **root の再定義** | **任意の `btw` を新ページの `root` として独立できる** | 脱線先が大きく育ったとき、配下の `btw` 群ごと新しいページへ昇格（再定義）できる |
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
- ネイティブの `<textarea>` と、同一のフォント・行間・折り返しを持つ透明背景のオーバーレイ（backdrop）を重ねて描画。
- `Enter`、空行、箇条書き、複数行ドラッグ選択、コピペ、IME 変換、`⌘Z`（Undo）がすべて OS 標準通りに動作。
- 本文中で **`btw` の分岐元になった語句／行** は控えめなマーカー下線でハイライトされ、**インライン `#タグ`** は淡いタグ背景でハイライトされる（横幅メトリクスを変えないためキャレット位置は一切ずれない）。
- 親メモの本文を後から編集しても、編集前後の共通プレフィックス／サフィックス差分から子 `btw` の `anchorStart` / `anchorEnd` を自動補正し、マーカー位置を追従させる。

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
   - 分岐元の引用表示（クリックで左メモのアンカー箇所へフォーカス）、`+ さらにbtw`、`独立ページにする`（`root` 再定義）、`削除`（配下に子がある場合は確認ダイアログ）、`一覧へ` を備える。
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

### 3.4 複数ページ管理と `root` の再定義
- **1ページ ＝ 1冊のメモ帳（1つの `root` とその `btw` ツリー）**:
  - 左端に開閉可能なフラットなページ一覧（ピン留め優先＋更新日時順）。フォルダや階層は作らない。
  - 新規作成時はタイトル入力を求めず即書き始められ、`root` メモの 1 行目をページタイトルとして表示する。
  - グラフ可視化は原則 1 ページ単位で描画し、思考ツリーが肥大化・混線しないように保つ。
- **全ページ横断 `#タグ`**:
  - `#タグ` の補完・関連メモ一覧・ホップは **すべてのページを横断** して機能する。
  - 関連メモカードには「ページ名 › ブランチパス」を表示し、別ページの特定 `btw` へも 1 クリックで移動できる。
- **`btw` からの `root` 再定義（独立ページ化 / Promote）**:
  - 任意の `btw` メモをベースに新しいページを作成し、その `btw` を新ページの `root` として再定義できる。
  - 配下にぶら下がっている子孫 `btw` 群も、親子関係とアンカーを維持したまま新ページの `page_id` へ一括移動する。
  - 元のページとの由来を残したい場合は、新ページ側に `origin_page_id` / `origin_quote`（任意）をメタ情報として保持する。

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
| **バックエンド API** | Go（`net/http` or `chi` ＋ `pgx`） | 本番は GCP Cloud Run（最小インスタンス 0） |
| **データベース** | PostgreSQL | ローカルは Docker（`compose.yaml`）、本番は **Neon**（無料枠・Scale-to-Zero・RLS 利用可） |
| **認証** | Clerk | Passkey ＋ Google OAuth / メールリンク併用（設定はダッシュボード管理、キーは Secret Manager） |
| **インフラ管理** | Terraform（`infra/`） | Cloudflare / GCP Cloud Run / Secret Manager / Neon をコード管理 |

### 5.2 レイヤー別の役割分担と重要ルール

「認証情報のメンテナンスを自前でやりたくない」「Passkey も使いたい」「`root` 再定義やタグ同期のトランザクションは安全に扱いたい」という要件から、役割を明確に分離する。

| レイヤー | 担当 | 管理するもの |
| :--- | :--- | :--- |
| **認証・アカウント管理** | **Clerk（完全委託）** | ログイン／サインアップ UI、Passkey（WebAuthn）、Google OAuth、メールリンク、セッション発行・更新、MFA、不正アクセス対策 |
| **アプリ API / トランザクション** | **Go API（Cloud Run）** | Clerk JWT の検証、`clerk_user_id → 自前 user_id` 解決、`root` 再定義やタグ同期の原子的トランザクション（`BeginTx`）、Webhook 受信 |
| **アプリデータ永続化** | **PostgreSQL（Neon / Docker）** | 自前 `users` / `auth_identities`（紐づけのみ）と、`pages` / `memos` / `memo_tags`、複合外部キー制約、RLS |

#### 設計上の重要ルール
- **自前 DB に認証の機密情報を持たない**: パスワードハッシュ、`sessions` テーブル、`passkeys` テーブルは一切作らない。メールアドレスや表示名・アイコンも基本的に Clerk 側（フロントの Clerk SDK / JWT）を正とし、自前 DB には持たない（二重管理・同期ズレを防ぐ）。
- **自前の `users.id`（ULID / UUIDv7 等）を 1 枚挟む**: `pages.user_id` や `memos.user_id` に Clerk の ID（`user_2xxx...`）を直接書かない。将来 Clerk から別認証（Auth0 / Firebase / Better Auth 等）へ移行したくなっても、メモデータ側の `user_id` を一切書き換えずに済む。
- **Passkey 単体にしない**: Passkey はベンダー間エクスポート不可＋端末紛失時の詰みリスクがあるため、Clerk 側で **Passkey ＋ Google OAuth（またはメールリンク）** を併用する。

### 5.3 想定ディレクトリ構成（モノレポ案）

```text
btw-memo/
├── Makefile            # make dev 一発で Postgres + Go + TanStack Start を起動
├── compose.yaml        # ローカル開発用 PostgreSQL
├── infra/              # Terraform（Cloudflare / GCP Cloud Run / Secret Manager / Neon）
│   └── environments/
│       └── prod/
├── backend/            # Go API サーバ（net/http or chi + pgx）
│   ├── cmd/server/
│   ├── internal/
│   │   ├── auth/       # ダミーミドルウェア → Phase 7 で Clerk JWT 検証に差し替え
│   │   ├── db/         # Postgres 接続・トランザクション・RLS セッション設定
│   │   ├── repo/       # userId 束縛リポジトリ層
│   │   └── handler/    # HTTP ハンドラ
│   ├── migrations/
│   └── Dockerfile
└── frontend/           # TanStack Start (React + TypeScript)
    └── src/
        ├── routes/
        ├── components/
        └── lib/        # API クライアント・タグ抽出・アンカー補正など
```

> **PostgreSQL の利点**: ローカルは `compose.yaml` の Postgres、本番は Neon に接続先 URL（`DATABASE_URL`）を切り替えるだけで同一 SQL・標準 `BeginTx`・RLS がそのまま動く（将来 VM や Cloud SQL へ移すのも接続文字列の変更のみ）。

---

## 6. データモデル・DB スキーマ設計

### 6.1 本番 DB スキーマ（PostgreSQL）

設計ポイント：
1. **全アプリテーブルに `user_id` を持たせる**: `memo_tags` にも `user_id` を非正規化して持たせることで、全ページ横断の `#タグ` 補完・関連メモ検索が `WHERE user_id = $1 AND tag ...` の単一インデックスで完結し、他ユーザーのタグが絶対に混入しない。
2. **複合外部キー `(user_id, page_id)` / `(user_id, parent_id)` / `(user_id, memo_id)`**: 「他人のページやメモを親に指定して `btw` をぶら下げる」不正を DB 制約レベルで遮断する。
3. **時刻の型**: Unix ms を使う場合は PostgreSQL の 32bit `INTEGER` では溢れるため **`BIGINT`** を使用する（必要に応じて `TIMESTAMPTZ` へ置き換えても可）。

```sql
-- ============================================================
-- 1. ユーザー・認証紐づけテーブル（最小構成）
-- ============================================================

-- 自前の内部ユーザー（アプリのすべてのデータはこの id に紐づく）
CREATE TABLE users (
  id         TEXT PRIMARY KEY, -- ULID / UUIDv7（推測不可能な自前ID）
  created_at BIGINT NOT NULL,  -- Unix ms
  updated_at BIGINT NOT NULL
);

-- 外部認証（Clerk 等）と自前 users.id の紐づけ
-- 将来、認証プロバイダを乗り換える際はこのテーブルの差し替えだけで済む
CREATE TABLE auth_identities (
  id               TEXT PRIMARY KEY,
  user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider         TEXT NOT NULL, -- 'clerk'
  provider_user_id TEXT NOT NULL, -- Clerk の userId (例: 'user_2abc...')
  created_at       BIGINT NOT NULL,
  UNIQUE (provider, provider_user_id)
);
CREATE INDEX idx_auth_identities_user ON auth_identities(user_id);

-- ============================================================
-- 2. アプリデータテーブル（全テーブルに user_id ＋ 複合外部キー）
-- ============================================================

-- ページ（＝1冊のメモ帳。フラット管理、フォルダなし）
CREATE TABLE pages (
  id             TEXT PRIMARY KEY,
  user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  root_memo_id   TEXT,
  pinned         BOOLEAN NOT NULL DEFAULT FALSE,
  origin_page_id TEXT, -- btwから独立した場合の由来（任意）
  origin_quote   TEXT,
  created_at     BIGINT NOT NULL,
  updated_at     BIGINT NOT NULL,
  UNIQUE (user_id, id),
  FOREIGN KEY (user_id, origin_page_id) REFERENCES pages(user_id, id) ON DELETE SET NULL
);
CREATE INDEX idx_pages_user_order ON pages(user_id, pinned DESC, updated_at DESC);

-- メモ（＝1ブランチ。mergeなしの純粋な自己参照ツリー）
CREATE TABLE memos (
  id           TEXT PRIMARY KEY,
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  page_id      TEXT NOT NULL,
  parent_id    TEXT, -- root の場合は NULL
  anchor_start INTEGER,
  anchor_end   INTEGER,
  anchor_quote TEXT,
  text         TEXT NOT NULL DEFAULT '',
  color_index  INTEGER NOT NULL DEFAULT 0,
  created_at   BIGINT NOT NULL,
  updated_at   BIGINT NOT NULL,
  UNIQUE (user_id, id),
  FOREIGN KEY (user_id, page_id) REFERENCES pages(user_id, id) ON DELETE CASCADE,
  FOREIGN KEY (user_id, parent_id) REFERENCES memos(user_id, id) ON DELETE CASCADE
);
CREATE INDEX idx_memos_user_page ON memos(user_id, page_id);
CREATE INDEX idx_memos_user_parent ON memos(user_id, parent_id);

-- 全ページ横断のインライン #タグ検索インデックス（本文保存時に自動同期）
CREATE TABLE memo_tags (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  memo_id TEXT NOT NULL,
  tag     TEXT NOT NULL,
  PRIMARY KEY (user_id, memo_id, tag),
  FOREIGN KEY (user_id, memo_id) REFERENCES memos(user_id, id) ON DELETE CASCADE
);
CREATE INDEX idx_memo_tags_user_tag ON memo_tags(user_id, tag);
```

### 6.2 `btw` を新ページの `root` に再定義（Promote）する際のデータ操作

1 トランザクション内で以下を実行する：

1. 対象 `btw` およびその全子孫メモを再帰 CTE（`WITH RECURSIVE`）で取得（`user_id` 一致確認、対象が既に `root` の場合はエラー）。
2. `pages` に新レコードを作成（`root_memo_id = 対象btw.id`、任意で `origin_page_id` / `origin_quote` を記録）。
3. 対象 `btw` の `parent_id`, `anchor_start`, `anchor_end`, `anchor_quote` を `NULL` に更新。
4. 対象 `btw` および取得した全子孫メモの `page_id` を新ページ ID に一括更新。

### 6.3 （参考）プロトタイプ時のクライアント状態モデル

プロトタイプで検証した 1 ページ分のフロントエンド状態構造（`window.sessionStorage` キー `btw_memo_state_v2`）。UI 状態やアンカー表現の参照用：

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
2. 見つからなければ、新しい自前 `user_id`（ULID / UUIDv7）を生成し、1 トランザクション内で `users` と `auth_identities` を作成する（同時リクエスト競合時は `UNIQUE (provider, provider_user_id)` 制約違反を捕捉して再 `SELECT` する冪等実装にする）。

#### 3. 退会・削除の同期：Clerk Webhook（`user.deleted`）
- Clerk の Webhook エンドポイント（例: `POST /api/webhooks/clerk`）を Go API に 1 本用意する。
- Svix 署名ヘッダを必ず検証した上で、`user.deleted` イベントを受け取ったら：
  - `auth_identities` から該当 `user_id` を特定し、`DELETE FROM users WHERE id = $1` を実行。
  - `ON DELETE CASCADE` により、該当ユーザーの `pages` / `memos` / `memo_tags` が DB から一括で完全削除される。

### 7.2 多層防御とトランザクション設計

以下の 4 層でユーザー隔離とデータ整合性を担保する：

1. **認証ミドルウェア層**: すべての業務 API は認証ミドルウェアを通過し、検証済みの `ctx.UserID` だけを受け取る。
2. **データアクセス層（Repository ラッパー）**: DB 呼び出しを `repo.NewUserRepo(db, userID)` のように **`userId` 束縛済みのリポジトリ経由に限定**し、`WHERE user_id = $1` の書き忘れを構造的に防ぐ。
3. **DB 制約 ＋ トランザクション（`BeginTx`）**:
   - 複合外部キー `(user_id, page_id)` / `(user_id, parent_id)` により、他ユーザーのリソース参照を PostgreSQL エンジン側で拒否。
   - 複数テーブルを跨ぐ更新は標準トランザクションで原子的に実行する。
4. **PostgreSQL Row Level Security（RLS）**（Phase 8 で有効化）:
   - 全テーブルに `user_id` が揃っているため、トランザクション開始時に `SET LOCAL app.current_user_id = ...` を設定して RLS ポリシーを有効化すれば、万一クエリに `WHERE user_id` を書き漏らしても DB 層で完全に遮断できる。

#### `btw-memo` 特有の境界チェックとトランザクション

| 操作 | 起きうる事故 | 防ぎ方 |
| :--- | :--- | :--- |
| **`btw` 新規作成** | 他人の `memo.id` を `parent_id` に指定 | 複合外部キー `(user_id, parent_id)` ＋ `WHERE user_id = $1` で拒否 |
| **メモ保存＋タグ同期** | 本文だけ更新されて `#タグ` や子アンカー位置が不整合になる | `memos` 更新・子アンカー補正・`memo_tags` 差し替えを 1 トランザクションで一括実行 |
| **`root` 再定義（独立ページ化）** | 途中失敗でツリーが分裂する／他人の枝を奪う | 再帰 CTE で対象と全子孫（`user_id = $1`）を取得し、`pages` 作成＋対象 `parent_id = NULL`＋子孫 `page_id` 更新を 1 トランザクションで一括実行 |
| **`#タグ` 補完・関連メモ取得** | 他ユーザーのタグ名や件数が補完候補に漏れる | `memo_tags` を必ず `WHERE user_id = $1` で絞る |
| **不正 ID へのアクセス（IDOR）** | 他人の ID か存在しない ID かを推測される | 推測不能な ULID / UUIDv7 を採用し、権限不一致時も `403` ではなく一律 `404 Not Found` を返す |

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
   - Phase 1〜6 は Go 側に 10 行の「固定ダミーユーザー注入ミドルウェア（`user_id = "u_dev"`）」だけ置いて開発する。
   - アプリ本体が動いてからミドルウェアを Clerk JWT 検証に差し替えるだけで済むため、序盤で認証設定に詰まらない。
3. **毎フェーズ「動く状態（`curl` やブラウザで確認できる状態）」で区切る**
   - 1 フェーズが終わるたびにコミットし、自分でコード全体が頭に入っている状態をキープする。

---

### 8.2 フェーズ別 実装手順

#### Phase 0: 骨格と疎通確認（最小の Hello World）
**ゴール**: `make dev` 一発で Postgres ＋ Go ＋ TanStack Start が立ち上がり、画面から API を 1 本叩ける状態を作る。

- [ ] `compose.yaml`（ローカル PostgreSQL）と `Makefile`（`make dev`）を用意
- [ ] `backend/` に Go プロジェクトを作成し、`GET /api/health`（`{"ok": true}`）を実装
- [ ] `frontend/` に TanStack Start プロジェクトを作成し、開発用プロキシ（または CORS）で `/api/health` を呼んで表示
- **確認（Done）**: `make dev` で起動し、ブラウザに Go サーバからのレスポンスが表示される

---

#### Phase 1: DB 作成 ＋ Go の最小 CRUD（ダミーユーザー固定）
**ゴール**: `btw` なしの「普通の複数ページメモ帳」を支える最小バックエンドを作る。

- [ ] `migrations/001_init.sql` に `users` / `auth_identities` / `pages` / `memos` / `memo_tags` を作成（[6.1 本番 DB スキーマ](#61-本番-db-スキーマpostgresql)）
- [ ] Go にダミー認証ミドルウェアを追加（常に `ctx.UserID = "u_dev"` を注入、初回起動時に `u_dev` をシード）
- [ ] `userId` 束縛リポジトリ（`NewUserRepo(db, userID)`）の土台を作成
- [ ] 最小 API 4 本を実装：
  - `GET /api/pages`（フラット一覧：ピン留め・更新順）
  - `POST /api/pages`（新ページ＋空の `root` メモを 1 トランザクションで作成）
  - `GET /api/pages/:pageId`（ページ情報＋配下の全メモ取得）
  - `PATCH /api/memos/:memoId`（本文 `text` 保存＋ページの `updated_at` 更新）
- **確認（Done）**: `curl` でページ作成 → メモ更新 → 一覧・詳細取得ができ、サーバ再起動してもデータが残る

---

#### Phase 2: TanStack Start で「普通の自由メモ帳」を動かす（まだ `btw` なし）
**ゴール**: まず「書きやすい複数ページメモ帳」としてストレスなく書ける状態を作る。

- [ ] API クライアント（TanStack Query 推奨）を用意
- [ ] 左端に開閉できるフラットなページ一覧（新規作成・切替・1行目をタイトル表示）
- [ ] メイン領域に素の `<textarea>` 1 枚（デバウンス 400〜500ms で自動保存＋保存状態インジケータ）
- **確認（Done）**: 複数ページを行き来しながら普通にメモを書いてリロードしても復元される

---

#### Phase 3: `btw` 分岐と 2 ペイン・スライド UI（コア体験）
**ゴール**: `btw-memo` の核である「親を flush しない 2 ペイン・スライド」を完成させる。

- **Go 側**:
  - [ ] `POST /api/memos/:memoId/btw`（アンカー情報を受け取り、子 `btw` メモを作成）
  - [ ] `PATCH /api/memos/:memoId` を拡張（親の本文変更時に子 `btw` のアンカー位置を保存できるようにする）
  - [ ] `DELETE /api/memos/:memoId`（配下サブツリーごと削除、複合外部キー＋`user_id` 検証）
- **フロント側**:
  - [ ] `<textarea>` ＋ 透明 backdrop によるアンカーハイライト表示（横幅メトリクス不変）
  - [ ] 親本文編集時の子アンカー自動追従（共通プレフィックス／サフィックス差分補正）
  - [ ] ドラッグ選択時のフローティング `+ btw` ボタン ＆ `⌘B` / `Ctrl+B` ショートカット
  - [ ] 2 ペイン・スライド（右ペインからさらに `btw` で左へスライド、`Esc` / `Alt+←` / パンくずで戻る）
  - [ ] 左アンカー ⇄ 右ペイン間の破線 SVG コネクタ
  - [ ] 右ペイン未選択時の「余白（このメモからの `btw` 一覧）」
- **確認（Done）**: 元のメモを見失わずに何段でも `btw` を掘って戻れ、親メモ編集後もマーカーが追従する

---

#### Phase 4: Scrapbox 風インライン `#タグ`（全ページ横断）
**ゴール**: 異なるページ・異なる `btw` 枝どうしを `#タグ` で横に繋ぐ。

- **Go 側**:
  - [ ] `PATCH /api/memos/:memoId` のトランザクション内で本文から `#タグ` を抽出し、`memo_tags` を差分同期
  - [ ] `GET /api/tags`（ログインユーザーの全ページ横断タグ一覧＋件数）
  - [ ] `GET /api/tags/:tag/memos`（指定タグを含む全メモ一覧＋所属ページ情報）
- **フロント側**:
  - [ ] backdrop にインライン `#タグ` ハイライトを追加（見出し・URL・句読点の誤爆防止込み）
  - [ ] `#` 入力中の既存タグ補完バー（`Tab` で補完、`Enter` は奪わない）
  - [ ] 右ペインの 3 つ目の状態「`#タグ` 関連メモ一覧」を追加（左ペインを消さずに別ページの `btw` へホップ）
  - [ ] メモ下部トレイ（現在メモの `#タグ` ＆ 子 `btw` チップ）
- **確認（Done）**: ページ A とページ B の `btw` に同じ `#タグ` を書き、右ペイン経由で行き来できる

---

#### Phase 5: `root` 再定義（`btw` の独立ページ化）
**ゴール**: 育った `btw` を配下ごと新しいページへ昇格できるようにする。

- **Go 側**:
  - [ ] `POST /api/memos/:memoId/promote` をトランザクションで実装：
    1. 対象メモと全子孫を再帰 CTE で取得（`user_id` 一致確認）
    2. 新規 `pages` レコード作成（`root_memo_id = 対象ID`、`origin_page_id` / `origin_quote` 記録）
    3. 対象メモの `parent_id` / `anchor_*` を `NULL` に更新
    4. 対象および全子孫メモの `page_id` を新ページ ID に一括更新
- **フロント側**:
  - [ ] 右ペインの `btw` ヘッダに「独立ページにする」ボタンを追加し、実行後に新ページへ遷移
- **確認（Done）**: 2 階層目の `btw` を独立ページ化し、配下の子 `btw` も壊れず新ページに移っている

---

#### Phase 6: グラフ可視化モード（`⌘G`）
**ゴール**: 1 ページ内の思考の分岐を Git 路線図として俯瞰・ジャンプできるようにする。

- **Go 側**: 追加 API 不要（Phase 1 の `GET /api/pages/:pageId` のデータで完結）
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
  - Neon（PostgreSQL プロジェクト・ブランチ・接続文字列管理）
- [ ] `backend/Dockerfile` のマルチステージビルド化（軽量 Go バイナリイメージ）
- [ ] Clerk の本番キー／Webhook Secret を Secret Manager 経由で Cloud Run へ注入
- [ ] 仕上げ機能（任意）：ページのピン留め（`PATCH /api/pages/:pageId`）、Markdown エクスポート、PostgreSQL RLS ポリシーの有効化
- **確認（Done）**: `terraform apply` で本番環境が立ち上がり、独自ドメイン＋Passkey ログインで動作する

---

### 8.3 AI と一緒に進めるときのコツ
- 一度に「全部作って」と頼まず、**「今日は Phase 1 だけ」「まずは `migrations/001_init.sql` と `GET/POST /api/pages` だけ」** のように 1 フェーズ（または半フェーズ）単位で進める。
- 各フェーズの終わりに **「変更したファイルとデータの流れを 5 行で説明して」** と確認しながら進めると、コードの全体像を見失わずに気持ちよく完走できる。

---

## 9. 今後の拡張候補

- **閲覧専用リンク共有**: 既存の `user_id` 隔離はそのまま維持し、`page_shares (token, user_id, page_id, expires_at)` テーブルを外付けして、公開読み取り専用エンドポイントだけ `token` で認可する。
- **全文検索**: 全ページ・全ブランチ横断のインクリメンタル検索（ヒット箇所の親文脈ごとジャンプ）。
- **Scrapbox 風リンクの拡張**: 必要に応じて `[ページ名]` ブラケット記法や、2 ホップ先の関連メモ表示。
- **JSON エクスポート／インポート**: バックアップ・別環境移行用。
- **オプションの AI 連携**: 特定の `btw` 枝だけ文脈（親メモ＋引用箇所）付きで AI に壁打ち・質問できる機能。
