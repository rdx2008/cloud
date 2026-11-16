# Rodar em desenvolvimento

1. Backend (a partir de `drive/`): `go run .` — escuta em `:5212` e cria `cloudreve.db` (sqlite) e a conta admin na primeira execução (a senha sai no log).
   Requer `application/statics/assets.zip` (ver baseline.md).
2. Front-end (a partir de `drive/assets/`): `npm run dev` (vite) — faz proxy para `http://localhost:5212`.
3. Testes Go: `go test ./inventory/... ./service/... ./pkg/...` (3 pacotes antigos já não compilam: cache, conf, request).
4. Regenerar o ent: `cd ent && GOTOOLCHAIN=go1.26.5 go generate ./...` (com Go 1.27 o gerador falha por causa do x/tools antigo).
