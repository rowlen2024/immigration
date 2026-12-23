#!/bin/bash
# 在生产宿主机上将 Certbot 续签的后台证书交给 Nginx，保留官网证书。
set -euo pipefail
umask 077

domain=admin.northstarvisa.com
lineage="/etc/letsencrypt/live/$domain"
# Certbot 会为每份续签成功的证书调用目录内的全部部署脚本。
[[ "$RENEWED_LINEAGE" == "$lineage" ]] || exit 0

# 与应用发布共用锁，避免切换容器时重载了旧实例。
exec 9>/root/workspace/immigration/releases/application-release.lock
flock -w 300 9
openssl verify -verify_hostname "$domain" -untrusted "$lineage/chain.pem" "$lineage/cert.pem"
cmp <(openssl x509 -in "$lineage/fullchain.pem" -pubkey -noout) \
    <(openssl pkey -in "$lineage/privkey.pem" -pubout)

# 在挂载目录内替换文件，容器无需访问 Certbot 账户或其他域名的私钥目录。
cd /etc/ssl/cert
install -m 600 "$lineage/privkey.pem" "$domain.key.new"
install -m 644 "$lineage/fullchain.pem" "$domain.pem.new"
mv -f "$domain.key.new" "$domain.key"
mv -f "$domain.pem.new" "$domain.pem"
docker exec immigration-nginx nginx -t
docker exec immigration-nginx nginx -s reload
