# 后台免费 HTTPS 证书申请与续期

[北极星后台](https://admin.northstarvisa.com/admin/login)单独使用 **Let’s Encrypt** 签发的免费域名证书。官网原证书只覆盖 `northstarvisa.com` 和 `www.northstarvisa.com`，根域名的 HSTS 又要求子域名使用 HTTPS，因此 Chrome 访问后台时会拒绝官网证书。

这次用 **Certbot + HTTP-01** 证明我们能控制后台域名。Certbot 在服务器上生成密钥并写入临时验证文件，Let’s Encrypt 从公网 80 端口读取文件。验证通过后，Certbot 取得证书，Nginx 按访问域名选择对应证书。已有域名解析指向这台服务器，因此全程无需修改 DNS、提供 DNS 账号或替换官网证书。详见 [Let’s Encrypt 验证方式](https://letsencrypt.org/zh-cn/docs/challenge-types/)和 [Certbot 的 webroot 用法](https://eff-certbot.readthedocs.io/en/stable/using.html#webroot)。

**现网已经签发并启用自动续期。** 日常维护直接看[验收](#验收)和[自动续期](#自动续期)。下文记录 2026-12-23 从后台仅有 HTTP 的旧环境升级的操作。首张证书到期日为 2027-03-23，续期后以实际查询结果为准。

| 阶段 | 谁负责 | 结果 |
| --- | --- | --- |
| 申请 | 宿主机上的 Certbot | 生成私钥，向 Let’s Encrypt 发起申请 |
| 验证 | Nginx 和 Let’s Encrypt | 通过公网 HTTP 验证文件，签发后台域名证书 |
| 部署 | [部署脚本](../scripts/deploy-admin-cert.sh)和 Nginx | 安装完整证书链与私钥，重载后通过 HTTPS 提供后台服务 |
| 续期 | `certbot.timer` | 到期前自动重新验证和签发，成功后再次执行部署脚本 |

## 首次申请

除标明在开发机执行的命令外，以下命令均在 Ubuntu 22.04 生产宿主机上用 root 和 Bash 执行。按顺序使用同一个终端，每一步成功后再继续。Nginx 在 Docker 容器内，Certbot 和定时任务在宿主机上。

### 1. 检查域名和入口

```bash
cd /root/workspace/immigration
domain=admin.northstarvisa.com
web=/etc/ssl/cert/acme-webroot
dig +short "$domain" A
dig +short "$domain" AAAA
docker compose -f docker-compose.yml ps nginx
docker inspect immigration-nginx --format '{{range .Mounts}}{{println .Source .Destination}}{{end}}'
```

确认域名的公网地址都能访问这台入口，包括存在的 IPv6 地址。安全组和防火墙需允许公网访问 TCP 80 和 443，宿主机能通过 HTTPS 访问 Let’s Encrypt。确认容器将宿主机的 `/etc/ssl/cert` 挂到了同名目录。

```bash
apt-get install -y --no-install-recommends --no-upgrade certbot
certbot --version
certbot certificates
install -d -m 755 "$web" "$web/.well-known" "$web/.well-known/acme-challenge"
```

这次使用 Ubuntu 软件源的 Certbot 1.21.0。若已存在同名证书，先检查有效期和部署状态，避免重复签发。

### 2. 先让 HTTP 验证路径可用

**首次申请时后台还没有证书，直接启动引用该证书的 Nginx 会失败。** 这次先在运行中的旧 Nginx 上临时增加验证路径，保留原有站点和代理。已包含该路径的入口只需验证文件可读。

```bash
work=$(mktemp -d /root/workspace/immigration/admin-tls.XXXXXXXX)
cp -p docker-compose.yml "$work/docker-compose.yml"
docker exec immigration-nginx cat /etc/nginx/nginx.conf > "$work/nginx.conf.before"
cp "$work/nginx.conf.before" "$work/bootstrap.conf"
```

编辑 `$work/bootstrap.conf`，在 `listen 80` 且 `server_name admin.northstarvisa.com` 的 `server` 内加入以下片段。若有整站跳转，将跳转放入 `location /`，让验证路径能直接返回文件。

```nginx
location ^~ /.well-known/acme-challenge/ {
    root /etc/ssl/cert/acme-webroot;
    try_files $uri =404;
}
```

先检查候选配置，再替换容器内的临时配置并重载。容器重建会丢失这次临时修改，后面还要发布正式镜像。

```bash
docker cp "$work/bootstrap.conf" immigration-nginx:/tmp/immigration-acme.conf
docker exec immigration-nginx nginx -t -c /tmp/immigration-acme.conf &&
  docker exec immigration-nginx cp /tmp/immigration-acme.conf /etc/nginx/nginx.conf &&
  docker exec immigration-nginx nginx -t &&
  docker exec immigration-nginx nginx -s reload
```

创建一个随机测试文件，复制输出的 URL 到另一台联网机器，用 `curl.exe -fsS "输出的URL"` 访问。应直接返回同一串随机值。浏览器可能因 HSTS 自动升级到 HTTPS，无法验证 80 端口的实际响应。

```bash
token=$(openssl rand -hex 20)
probe="$web/.well-known/acme-challenge/$token"
printf '%s\n' "$token" > "$probe"
chmod 644 "$probe"
echo "http://$domain/.well-known/acme-challenge/$token"
echo "$token"
```

核对通过后，在原终端执行 `unlink "$probe"`，只清理刚创建的测试文件。验证 URL 返回 404、跳转或前端 HTML 时，先排查目录权限、挂载和 Nginx 规则。

### 3. 先演练，再正式签发

以下是本次申请使用的参数。`certonly` 让 Certbot 负责签发和保存证书，Nginx 配置由项目维护。`-w` 指向站点根目录，Certbot 会自行追加 `.well-known/acme-challenge/`。`--cert-name` 与部署脚本匹配，`-d` 指定证书实际覆盖的域名。

本次用 `--agree-tos` 接受服务条款，用 `--register-unsafely-without-email` 注册了无联系邮箱的账户。新注册如需留运维联系方式，可将后一个参数替换为 `--email` 加实际邮箱。

```bash
args=(certonly --non-interactive --agree-tos --register-unsafely-without-email
      --webroot -w "$web" --cert-name "$domain" -d "$domain")
certbot "${args[@]}" --dry-run
```

看到 `The dry run was successful` 后再执行正式申请，并用 OpenSSL 校验证书链及域名。

```bash
certbot "${args[@]}"
lineage="/etc/letsencrypt/live/$domain"
openssl verify -verify_hostname "$domain" -untrusted "$lineage/chain.pem" "$lineage/cert.pem"
```

期望结果为 `cert.pem: OK`。证书和私钥都保留在服务器，后续部署只需将完整证书链和配套私钥安装到挂载目录。

| Certbot 管理的文件 | Nginx 读取的文件 | 权限 |
| --- | --- | --- |
| `/etc/letsencrypt/live/admin.northstarvisa.com/fullchain.pem` | `/etc/ssl/cert/admin.northstarvisa.com.pem` | `644` |
| `/etc/letsencrypt/live/admin.northstarvisa.com/privkey.pem` | `/etc/ssl/cert/admin.northstarvisa.com.key` | `600` |

### 4. 安装部署脚本和首次证书

在开发机仓库根目录用 PowerShell 上传[部署脚本](../scripts/deploy-admin-cert.sh)。把 `$target` 改为已配置 SSH 登录的生产主机。生产目录只部署镜像，脚本需单独上传。

```powershell
$target = 'root@生产主机'
scp scripts/deploy-admin-cert.sh "${target}:/root/workspace/immigration/deploy-admin-cert.sh"
```

回到宿主机原终端。脚本会等待应用发布锁，执行时不要在外层持有同一把锁。它只处理指定的后台证书目录，验证域名、证书链和公私钥配对后安装文件，最后检查并重载运行中的 Nginx。

```bash
mkdir -p /root/workspace/immigration/releases
hook=/etc/letsencrypt/renewal-hooks/deploy/immigration-admin
install -D -m 700 -o root -g root deploy-admin-cert.sh "$hook"
RENEWED_LINEAGE="$lineage" "$hook"
```

这次旧 Nginx 仍在运行，手动执行脚本完成首次安装。若是新机且尚无容器，先通过临时 HTTP 入口完成验证，按上表用 `install -m` 安装两个文件，备齐官网证书后启动正式容器，再验证部署脚本。

### 5. 只更新 Nginx

[正式配置](../nginx/nginx.conf)为后台独立监听 443，保留 HTTP 验证路径，其他 HTTP 请求以 308 跳转到后台 HTTPS。配置由 [Dockerfile](../nginx/Dockerfile) 复制进镜像。这次发布的镜像为 `immigration/immgration_nginx:v2.4.1`，仓库名保留线上拼写。

在服务器的 `docker-compose.yml` 中仅更新 `services.nginx.image`，保留私仓前缀、前后端标签和数据卷。已有更新版入口时保留更新版。按[部署指南](../DEPLOY.md#3-核对迁移并更新应用)先检查新镜像，再单独切换入口。

```bash
docker compose -f docker-compose.yml config --quiet &&
  docker compose -f docker-compose.yml pull nginx &&
  docker compose -f docker-compose.yml run --rm -T --no-deps --pull never nginx nginx -t &&
  docker compose -f docker-compose.yml up -d --no-deps --no-build --pull never nginx
```

## 验收

在宿主机执行。比较 Certbot 当前证书与公网实际返回证书的 SHA-256 指纹，两个值应一致。检查域名时带上 SNI，避免拿到默认官网证书。

```bash
domain=admin.northstarvisa.com
openssl x509 -in "/etc/letsencrypt/live/$domain/cert.pem" -noout -fingerprint -sha256
openssl s_client -connect "$domain:443" -servername "$domain" \
  -verify_hostname "$domain" -verify_return_error </dev/null 2>/dev/null |
  openssl x509 -noout -fingerprint -sha256 -dates -ext subjectAltName
curl -sS -o /dev/null -w '%{http_code} %{redirect_url}\n' "http://$domain/admin/login?from=test"
curl -fsS -o /dev/null -w '%{http_code}\n' "https://$domain/admin/login"
curl -fsS "https://$domain/api/v1/health"
```

预期 HTTP 返回 308，目标地址保留 `/admin/login?from=test`。HTTPS 登录页返回 200，健康接口返回 `status=ok`。再用 Chrome 打开后台，确认登录框可见且没有证书警告。官网首页应返回 200，旧入口 `https://www.northstarvisa.com/admin` 仍返回 410。

## 自动续期

Ubuntu 的 `certbot.timer` 定期运行 `certbot renew`。Certbot 复用首次申请保存的域名和验证目录，成功续签后执行[部署钩子](https://eff-certbot.readthedocs.io/en/stable/using.html#renewing-certificates)。保留公网 80 端口、验证路由和挂载目录。官网证书单独维护。

```bash
systemctl is-enabled certbot.timer
systemctl is-active certbot.timer
systemctl list-timers certbot.timer
certbot certificates --cert-name admin.northstarvisa.com
certbot renew --cert-name admin.northstarvisa.com --dry-run --no-random-sleep-on-renew
```

定时器应为 `enabled` 和 `active`。若尚未启用，执行 `systemctl enable --now certbot.timer`。`certbot renew --dry-run` 只做续期演练，`--no-random-sleep-on-renew` 跳过本次随机等待。线上 Certbot 1.21.0 在演练中不会执行部署脚本。需要验证重载时，单独运行下列命令使用现有正式证书，再按[验收](#验收)核对指纹。

```bash
RENEWED_LINEAGE=/etc/letsencrypt/live/admin.northstarvisa.com \
  /etc/letsencrypt/renewal-hooks/deploy/immigration-admin
```

## 排障与恢复

| 现象 | 先检查什么 |
| --- | --- |
| 签发或续期提示 `unauthorized` | 重做第 2 步的公网文件测试，确认每个解析地址都能访问同一验证文件。查看 `/var/log/letsencrypt/letsencrypt.log`。 |
| Chrome 仍报域名不匹配 | 检查公网证书的 `subjectAltName` 是否包含后台域名。用 `docker exec immigration-nginx nginx -T` 核对 443 主机和证书路径，用 `docker compose -f docker-compose.yml ps nginx` 查看镜像版本。 |
| Certbot 已续签，公网仍是旧证书 | 查看 `journalctl -u certbot.service -n 80 --no-pager`，检查脚本权限、证书目录名、发布锁和容器状态。修复后单独执行部署脚本并核对指纹，无需重新签发。 |
| 重载失败 | 脚本在 `nginx -t` 前已替换磁盘文件。保留正在运行的容器，检查错误并恢复上一组匹配且有效的证书和私钥。待 `nginx -t` 通过后再重载。 |

迁机前受限备份 `/etc/letsencrypt/`、`/etc/ssl/cert/` 和生产 Compose 文件。保留权限与符号链接，尤其是 `live/` 指向 `archive/` 的链接。私钥、账户和备份只保存在受控位置，禁止提交仓库或打入镜像。
