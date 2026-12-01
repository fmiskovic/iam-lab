#!/bin/sh
# Creates the lab's certificate authority and a certificate for sso.lab, once per volume.
# Passkeys need HTTPS: the proxies serve this certificate, the browsers trust the CA.
# The CA's private key is deleted right away, so it can't sign anything else.
set -eu
cd /certs

apk add --no-cache openssl >/dev/null

if [ -s ca.crt ] && [ -s sso.lab.crt ] && openssl x509 -checkend 86400 -noout -in sso.lab.crt >/dev/null; then
  echo "Certificates exist and are valid for at least another day."
  exit 0
fi

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 90 \
  -subj "/CN=iam-lab passkeys CA" -keyout ca.key -out ca.crt \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null

openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
  -subj "/CN=sso.lab" -keyout sso.lab.key -out sso.lab.csr 2>/dev/null
cat >sso.lab.ext <<'EOF'
subjectAltName = DNS:sso.lab
basicConstraints = critical, CA:FALSE
keyUsage = critical, digitalSignature
extendedKeyUsage = serverAuth
EOF
openssl x509 -req -in sso.lab.csr -CA ca.crt -CAkey ca.key -CAcreateserial -days 90 \
  -extfile sso.lab.ext -out sso.lab.crt 2>/dev/null

rm -f ca.key ca.srl sso.lab.csr sso.lab.ext
chmod 644 ca.crt sso.lab.crt
chmod 600 sso.lab.key
echo "Created a CA and a certificate for sso.lab, valid for 90 days."
