# DNS Playground - Catalog Zone 検証環境

BIND9 セカンダリサーバと Go製マスターDNSサーバを Docker Compose で構築し、
Catalog Zone によるゾーン自動更新・同期の動作を検証する環境です。

## 構成

```
┌─────────────────┐         ┌─────────────────┐
│   Go Master     │ NOTIFY  │  BIND9 Secondary│
│   (10.0.2.10)   │────────>│  (10.0.2.11)    │
│   Port: 5353    │<────────│  Port: 5354     │
│                 │  AXFR   │                 │
└─────────────────┘         └─────────────────┘
        │                           │
        └───────────┬───────────────┘
                    │
            ┌───────┴───────┐
            │   Host PC     │
            │  dig queries  │
            └───────────────┘
```

## 提供ゾーン

| ゾーン名 | 説明 |
|---------|------|
| `catalog.internal.` | Catalog Zone (メンバーゾーン管理) |
| `example.com.` | サンプルゾーン (Aレコード, MX, TXT) |
| `team-jj.com.` | サンプルゾーン (A, AAAA) |

## 起動方法

```bash
# ビルドと起動
docker compose up --build -d

# ログ確認
docker compose logs -f

# 停止
docker compose down
```

## 検証手順

### 1. マスターサーバへの問い合わせ

```bash
# SOAレコード確認
dig @localhost -p 5353 example.com SOA

# Aレコード確認
dig @localhost -p 5353 www.example.com A

# Catalog Zone確認
dig @localhost -p 5353 catalog.internal SOA
dig @localhost -p 5353 version.catalog.internal TXT

# Catalog Zone メンバー確認
dig @localhost -p 5353 example-com.zones.catalog.internal PTR
dig @localhost -p 5353 team-jj-com.zones.catalog.internal PTR
```

### 2. セカンダリサーバへの問い合わせ

```bash
# セカンダリからゾーン取得確認 (同期後)
dig @localhost -p 5354 example.com SOA
dig @localhost -p 5354 www.example.com A

# team-jj.com ゾーン確認
dig @localhost -p 5354 www.team-jj.com A
dig @localhost -p 5354 ipv6.team-jj.com AAAA
```

### 3. ゾーン転送 (AXFR) 確認

```bash
# マスターからAXFR
dig @localhost -p 5353 example.com AXFR

# Catalog Zone のAXFR
dig @localhost -p 5353 catalog.internal AXFR
```

### 4. NOTIFY確認

```bash
# マスターのログを確認
docker compose logs master | grep NOTIFY

# セカンダリのログを確認
docker compose logs secondary | grep -i notify
```

### 5. Catalog Zone同期確認

```bash
# セカンダリでCatalog Zoneのメンバーが認識されているか確認
docker exec dns-secondary rndc zonestatus catalog.internal
docker exec dns-secondary rndc zonestatus example.com

# Catalog Zone経由で自動登録されたゾーンのログ確認
docker compose logs secondary | grep catz
```

### 6. ホスト側からゾーンファイルを確認

```bash
# ゾーンファイル一覧
ls -la ./secondary/zones/

# example.com ゾーンファイル (テキスト形式)
cat ./secondary/zones/__catz___default_catalog.internal_example.com.db

# team-jj.com ゾーンファイル
cat ./secondary/zones/__catz___default_catalog.internal_team-jj.com.db

# 全ゾーンダンプ
docker exec dns-secondary rndc dumpdb -zones
cat ./secondary/zones/named_dump.db
```

## トラブルシューティング

### セカンダリが同期しない場合

```bash
# BIND9の設定確認
docker exec dns-secondary named-checkconf /etc/bind/named.conf

# ゾーンファイル確認
docker exec dns-secondary ls -la /var/cache/bind/

# 手動でゾーン転送を実行
docker exec dns-secondary rndc retransfer catalog.internal
```

### ログ確認

```bash
# マスターログ
docker compose logs master

# セカンダリログ
docker compose logs secondary

# BIND詳細ログ
docker exec dns-secondary cat /var/log/bind/xfer.log
```

## ファイル構成

```
DNS-playground/
├── docker-compose.yaml
├── README.md
├── master/
│   ├── Dockerfile
│   ├── go.mod
│   ├── go.sum
│   ├── main.go
│   └── .air.toml                  # ホットリロード設定
└── secondary/
    ├── Dockerfile
    ├── config/
    │   ├── named.conf
    │   ├── named.conf.options
    │   └── named.conf.local
    └── zones/                     # ゾーンファイル (ホストからアクセス可能)
        ├── catalog.internal.db
        ├── __catz___default_catalog.internal_example.com.db
        └── __catz___default_catalog.internal_team-jj.com.db
```

## 参考資料

- [RFC 9432 - DNS Catalog Zones](https://datatracker.ietf.org/doc/html/rfc9432)
- [BIND 9 Administrator Reference Manual](https://bind9.readthedocs.io/)
- [miekg/dns - Go DNS library](https://github.com/miekg/dns)
