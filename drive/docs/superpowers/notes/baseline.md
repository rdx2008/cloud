# Baseline (antes de qualquer mudança) — 2026-11-16

Go 1.27.4 (go.mod pede 1.26.0, ok). Node 24.22.0.

## Backend
- `go build ./...` ok, **desde que exista `application/statics/assets.zip`** (embutido via `go:embed`; ignorado pelo git). Para desenvolver foi criado um zip mínimo com `assets/build/index.html` e `version.json`. Para empacotar o front-end real: zipar `assets/build` com prefixo `assets/build`.
- `go test ./inventory/... ./service/... ./pkg/... ./routers/...`: tudo ok **exceto 3 pacotes com testes antigos que não compilam** (já estavam assim no código original): `pkg/cache`, `pkg/conf`, `pkg/request`.

## Front-end (`assets/`)
- `package-lock.json` está desatualizado: `npm ci` falha. Usar o `yarn.lock` (como o build oficial): `npx -y yarn@1.22.22 install --frozen-lockfile`.
- `npm run build-prod` (com `tsc`) falha com **127 erros de tipo já existentes**. Referência: nenhuma mudança nossa pode aumentar esse número.
- `npm run build` (só vite) precisa de `NODE_OPTIONS=--max-old-space-size=8192` e passa.
- `eslint`: **8074 problemas** já existentes (8062 erros, 12 avisos).
- Portanto, o critério "sem erros novos" das tarefas de front-end é medido contra estes números: `npx tsc --noEmit | grep -c "error TS"` ≤ 127 e o build do vite passando.
