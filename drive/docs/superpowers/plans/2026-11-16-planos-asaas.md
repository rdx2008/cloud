# Planos e cobrança Asaas Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Planos com períodos (1/6/12 meses ou outros), cobrados por fatura avulsa do Asaas (Pix ou cartão), com vencimento, renovação, troca de plano com desconto proporcional e telas de admin e do usuário, dentro do Cloudreve v4.

**Architecture:** O vencimento e o plano do usuário vivem no Cloudreve (novos schemas ent `Plan`, `PlanPeriod`, `Order` e campos novos em `User`); o Asaas só emite e confirma cobranças. Regras de dinheiro e datas ficam em funções puras (`pkg/billing`), o Asaas atrás de uma interface pequena (`pkg/payment`), e o ciclo de vida roda num cron registrado como os já existentes. Front-end React substitui os stubs de `Settings/VAS` e adiciona páginas do usuário.

**Tech Stack:** Go 1.26, ent, gin, testify + `enttest` (sqlite) para testes; React 18 + Vite + MUI + Redux; API do Asaas v3.

**Spec:** `docs/superpowers/specs/2026-11-13-planos-asaas-design.md`

## Global Constraints

- Layout do repositório criado na Task 0: raiz `plataforma/`; backend em `plataforma/drive/`; front-end em `plataforma/drive/assets/`. **Todos os caminhos abaixo são relativos a `plataforma/drive/`**, e os do front-end começam com `assets/`.
- Valores em **centavos inteiros (`int64`)**, moeda fixa BRL. Só na fronteira com o Asaas viram reais decimais.
- Não usar assinatura nativa do Asaas nem tokenização de cartão: cada período é uma cobrança avulsa, tipo de cobrança `UNDEFINED` (cliente escolhe Pix ou cartão), conforme a Task 1 confirmar.
- Antecedência da nova fatura **7 dias**; tolerância após vencimento **5 dias** (usuário mantém o plano pago nesse intervalo); vencimento da cobrança de compra nova **3 dias**; vencimento da cobrança de renovação = data de expiração do plano. Todos configuráveis por setting.
- Valor mínimo de cobrança: `billing_min_charge_cents`, padrão `500` (a Task 1 confirma o mínimo real do Asaas).
- No máximo **um pedido `pending` por usuário**; criar outro cancela o anterior (também no Asaas).
- `plan_expires_at` nulo = "sem vencimento, nunca mexer". O job nunca rebaixa esses usuários.
- `previous_group_id` é gravado **só** quando o usuário ainda não tem plano pago ativo; renovação e troca não o sobrescrevem.
- Rebaixar nunca apaga arquivo. A cota excedida já bloqueia só novos uploads (`inventory.ErrInsufficientCapacity`); nada a construir.
- Chave do Asaas e token do webhook nunca saem inteiros do backend para o front-end (máscara `********`).
- Strings visíveis ao usuário em pt-BR (`assets/public/locales/pt-BR/`); chaves também em `en-US`.
- Mensagens de commit em português, uma por tarefa. Sem remoto configurado no repositório novo: só `git commit`.
- Licença GPL-3 mantida; não remover cabeçalhos de licença.

## Review Focus

1. Webhook repetido ou fora de ordem (`PAYMENT_RECEIVED` e `PAYMENT_CONFIRMED` da mesma cobrança, ou o mesmo evento duas vezes): concede **uma** vez só (Task 8).
2. Aritmética de mês no fim do mês (31/jan + 1 mês = 28 ou 29/fev, não 3/mar) e renovação com plano ainda ativo soma ao vencimento (Task 3).
3. Troca de plano em que o crédito é maior ou igual ao preço novo (troca sem cobrança) ou deixa o saldo abaixo do mínimo (cobra o mínimo) (Task 3 e 7).
4. Rebaixamento quando o admin moveu o usuário para outro grupo, ou o `previous_group_id` aponta para grupo apagado: nunca deixar o usuário sem grupo; cair no grupo padrão (Task 9).
5. CPF/CNPJ digitado com pontuação, com dígitos verificadores errados, ou só números repetidos (`111.111.111-11`) (Task 3).

---

### Task 0: Repositório e ambiente

**Files:**
- Create: `C:\Users\User\Downloads\plataforma\` (repositório git), com `drive/` = cópia de `cloudreve-src\cloudreve-master`, `drive/assets/` = cópia de `cloudreve-frontend-src\frontend-master`
- Modify: `drive/.gitmodules` (remover a entrada do submódulo `assets`)

**Interfaces:**
- Produces: repositório com commit inicial; Go instalado; `go build ./...` e `npm run build` verdes no estado original.

- [ ] **Step 1: Instalar Go (versão exigida por `go.mod`, 1.26.x)** com `winget install GoLang.Go` e abrir novo terminal. Verificação: `go version` mostra `go1.26`.
- [ ] **Step 2: Criar `plataforma/`, copiar as duas pastas, remover `drive/.gitmodules`, criar `.gitignore` raiz (`node_modules`, `*.db`, `.env`, binários) e `git init` + commit "Base: Cloudreve v4 e front-end sem alterações".** A cópia deixa os zips e pastas originais intactos.
- [ ] **Step 3: Baseline do backend.** Em `drive/`: `go build ./...` e `go test ./inventory/... ./service/... ./pkg/...`. Expected: build ok; anotar quais testes já falhavam antes de qualquer mudança em `docs/superpowers/notes/baseline.md`.
- [ ] **Step 4: Baseline do front-end.** Em `drive/assets/`: `npm ci` e `npm run build-prod`. Expected: build ok; `npm run lint` anotado no mesmo arquivo.
- [ ] **Step 5: Descobrir como rodar o conjunto em desenvolvimento** (backend `go run . ` na porta que o `vite.config.ts` usa como `backend`, front-end `npm run dev`) lendo `CONTRIBUTING.md` e `vite.config.ts`; escrever os comandos exatos em `docs/superpowers/notes/rodar-dev.md`, e subir os dois para ver a tela de login.
- [ ] **Step 6: Commit** "Notas de baseline e de execução em desenvolvimento".

---

### Task 1: Spike do Asaas no sandbox (portão de go/no-go)

**Files:**
- Create: `docs/superpowers/notes/asaas-spike.md`, `tools/asaasspike/main.go` (descartável, não entra em produção)

**Interfaces:**
- Produces: respostas escritas a (a) `billingType: UNDEFINED` deixa pagar com Pix e cartão no link? (b) quais eventos de webhook chegam para Pix e para cartão, e em que ordem; (c) nome do header de autenticação do webhook; (d) valor mínimo de cobrança; (e) CPF/CNPJ é obrigatório para criar cliente e cobrança? (f) formato do `invoiceUrl`; (g) como cancelar (`DELETE /v3/payments/{id}`) e o que o webhook manda.

- [ ] **Step 1: Pedir ao dono uma chave de API do sandbox do Asaas** e passá-la só por variável de ambiente `ASAAS_SANDBOX_KEY`; nunca gravar no repositório.
- [ ] **Step 2: Escrever `tools/asaasspike/main.go`** que, contra `https://api-sandbox.asaas.com`, cria um cliente (CPF de teste válido), cria uma cobrança `UNDEFINED` de R$ 10,00 vencendo em 3 dias com `externalReference`, imprime `invoiceUrl`, e cancela outra cobrança. Header de autenticação: `access_token`.
- [ ] **Step 3: Rodar, abrir o link e pagar uma vez por Pix (simulação do sandbox) e uma vez por cartão de teste**, usando um túnel (por exemplo `cloudflared tunnel --url http://localhost:PORT`) apontando para um receptor simples que apenas registra os webhooks recebidos (cabeçalhos e corpo).
- [ ] **Step 4: Preencher `asaas-spike.md` com (a) a (g)**, copiando um exemplo real de payload por evento.
- [ ] **Step 5: Decisão.** Se (a) for "não": parar e voltar ao dono com a alternativa do desenho (forma de pagamento escolhida antes do checkout, uma cobrança por forma). Se sim, ajustar as constantes da Task 5 com o que foi observado.
- [ ] **Step 6: Commit** "Spike do Asaas: resultados do sandbox".

---

### Task 2: Schemas de dados (Plan, PlanPeriod, Order, campos de User)

**Files:**
- Create: `ent/schema/plan.go`, `ent/schema/planperiod.go`, `ent/schema/order.go`
- Modify: `ent/schema/user.go` (campos novos), depois regenerar `ent/` com `go generate ./ent`
- Test: `inventory/plan_schema_test.go`

**Interfaces:**
- Produces (campos): `Plan{name string, description string, group_id int, is_active bool default true, sort_order int}`; `PlanPeriod{plan_id int, months int, price_cents int64, is_active bool default true}`; `Order{user_id int, plan_id int, period_id int, kind enum(new,renewal,change), months int, amount_cents int64, credit_cents int64 default 0, status enum(pending,paid,expired,cancelled,refunded), asaas_payment_id string optional unique, payment_url string optional, due_date time, paid_at time optional, period_start time optional, period_end time optional}`; `User` ganha `plan_id int optional`, `plan_order_id int optional`, `plan_expires_at time optional`, `previous_group_id int optional`, `tax_id string optional`, `phone string optional`, `asaas_customer_id string optional`. Sem arestas ent novas além de `Order`→`User` e `PlanPeriod`→`Plan`; `group_id` é inteiro simples.

- [ ] **Step 1: Escrever o teste `TestPlanSchema`** com `enttest.Open(t, "sqlite3", filepath.Join(t.TempDir(), "plan.db"))` (mesmo driver e import que `inventory/migration_oauth_test.go`): cria um plano com dois períodos; cria dois pedidos com o mesmo `asaas_payment_id` e espera erro de unicidade no segundo; cria dois pedidos sem `asaas_payment_id` e espera sucesso.
- [ ] **Step 2: Rodar `go test ./inventory -run TestPlanSchema -v`.** Expected: FAIL (tipos `Plan`, `Order` não existem).
- [ ] **Step 3: Escrever os três schemas e os campos de `User`** seguindo `ent/schema/user.go` (mixin `CommonMixin{}`, `field.Enum(...).Values(...)`); rodar `go generate ./ent`.
- [ ] **Step 4: Rodar o teste.** Expected: PASS. Rodar também `go build ./...`.
- [ ] **Step 5: Commit** "Schemas de plano, período e pedido; campos de assinatura no usuário".

---

### Task 3: Regras puras de dinheiro, datas e CPF/CNPJ (`pkg/billing`)

**Files:**
- Create: `pkg/billing/calc.go`, `pkg/billing/taxid.go`
- Test: `pkg/billing/calc_test.go`, `pkg/billing/taxid_test.go`

**Interfaces:**
- Produces:
  - `func ProrationCredit(paidCents int64, start, end, now time.Time) int64` — `floor(paid × segundos restantes ÷ segundos do período)`; 0 se `now >= end` ou `end <= start`; nunca acima de `paidCents`.
  - `func ChargeAfterCredit(priceCents, creditCents, minCents int64) (charge int64, free bool)` — `price-credit <= 0` ⇒ `(0, true)`; resto entre 1 e `min-1` ⇒ `(min, false)`; senão `(resto, false)`.
  - `func AddMonths(t time.Time, months int) time.Time` — soma meses sem estourar o mês (dia limitado ao último dia do mês de destino).
  - `func NextExpiry(current *time.Time, now time.Time, months int) time.Time` — base = o maior entre `now` e `*current`.
  - `func NormalizeTaxID(s string) (digits string, ok bool)` — remove pontuação; aceita CPF (11) e CNPJ (14) com dígitos verificadores válidos; rejeita sequências de dígitos repetidos.

- [ ] **Step 1: Escrever testes de tabela.** Asserções fixas: `ProrationCredit(10000, 1/jan, 31/jan, 21/jan)` = `3333`; `now` depois de `end` = `0`; `ChargeAfterCredit(5000, 5000, 500)` = `(0,true)`; `ChargeAfterCredit(5000, 4800, 500)` = `(500,false)`; `ChargeAfterCredit(5000, 0, 500)` = `(5000,false)`; `AddMonths(31/jan/2027, 1)` = `28/fev/2027`; `AddMonths(31/jan/2028, 1)` = `29/fev/2028`; `NextExpiry` com `current` no futuro soma a partir dele e com `current` nulo ou no passado soma a partir de `now`; `NormalizeTaxID("529.982.247-25")` = `("52998224725", true)`, `"111.111.111-11"` e `"529.982.247-24"` = `("", false)`, e um CNPJ válido com pontuação (`11.222.333/0001-81`) = `("11222333000181", true)`.
- [ ] **Step 2: Rodar `go test ./pkg/billing -v`.** Expected: FAIL (não compila).
- [ ] **Step 3: Implementar as cinco funções** nas assinaturas acima (inteiros, sem `float`, no crédito).
- [ ] **Step 4: Rodar.** Expected: PASS.
- [ ] **Step 5: Commit** "Regras puras de cobrança: crédito proporcional, meses e CPF/CNPJ".

---

### Task 4: Settings de cobrança e máscara de segredos

**Files:**
- Modify: `inventory/setting.go` (chaves padrão em `DefaultSettings`), `pkg/setting/provider.go` e `pkg/setting/types.go` (acessor e `CronTypeBilling`), `service/admin/site.go` (máscara em `GetSetting` e filtro em `SetSetting`), `service/basic/site.go` (campo `shop_nav_enabled`)
- Test: `service/admin/billing_settings_test.go`

**Interfaces:**
- Produces: chaves `asaas_api_key` (`""`), `asaas_env` (`sandbox`), `asaas_webhook_token` (`""`), `billing_renew_lead_days` (`7`), `billing_grace_days` (`5`), `billing_due_days` (`3`), `billing_min_charge_cents` (`500`), `cron_billing` (`@every 1h`), `shop_nav_enabled` (`0`). `setting.Provider.Billing(ctx) *BillingSetting` com `APIKey, Env, WebhookToken string; RenewLeadDays, GraceDays, DueDays int; MinChargeCents int64`. Constante `setting.CronTypeBilling = CronType("billing")`. Resposta de `/site/config` ganha `shop_nav_enabled bool`.

- [ ] **Step 1: Escrever `TestBillingSecretsMasked`:** `maskSettings(map[string]string{"asaas_api_key":"abc","site_name":"x"})` devolve `********` para `asaas_api_key` e mantém `site_name`; chave vazia continua vazia; `filterMaskedWrites` descarta entradas cujo valor é exatamente `********`.
- [ ] **Step 2: Rodar `go test ./service/admin -run TestBillingSecretsMasked -v`.** Expected: FAIL.
- [ ] **Step 3: Implementar `maskSettings` e `filterMaskedWrites` em `service/admin/site.go` e ligá-las** ao `GetSetting` e ao `SetSetting` (as chaves secretas: `asaas_api_key`, `asaas_webhook_token`). Acrescentar as chaves padrão, o acessor `Billing`, `CronTypeBilling` e `shop_nav_enabled` na config pública.
- [ ] **Step 4: Rodar o teste e `go build ./...`.** Expected: PASS.
- [ ] **Step 5: Commit** "Settings de cobrança, cron billing e máscara de segredos".

---

### Task 5: Cliente do Asaas (`pkg/payment`)

**Files:**
- Create: `pkg/payment/payment.go` (interface e tipos), `pkg/payment/asaas/client.go`, `pkg/payment/asaas/webhook.go`
- Test: `pkg/payment/asaas/client_test.go`, `pkg/payment/asaas/webhook_test.go`

**Interfaces:**
- Produces:
```go
package payment
type Customer struct{ Name, TaxID, Email, Phone string }
type ChargeRequest struct {
    CustomerID  string
    AmountCents int64
    DueDate     time.Time
    Description string
    ExternalRef string // id do Order
}
type Charge struct{ ID, PaymentURL string }
type Event struct{ Type, ChargeID, ExternalRef string }
var ErrUnauthorized = errors.New("payment: webhook unauthorized")
type Provider interface {
    EnsureCustomer(ctx context.Context, c Customer) (string, error)
    CreateCharge(ctx context.Context, r ChargeRequest) (*Charge, error)
    CancelCharge(ctx context.Context, chargeID string) error
    Ping(ctx context.Context) error
    ParseWebhook(r *http.Request) (*Event, error)
}
```
`asaas.NewClient(baseURL, apiKey, webhookToken string, httpc *http.Client) *Client` implementa `payment.Provider`. `baseURL` é `https://api-sandbox.asaas.com` (sandbox) ou `https://api.asaas.com` (produção).

- [ ] **Step 1: Escrever testes com `httptest.Server`** que fingem o Asaas: `CreateCharge` com 12345 centavos envia `value: 123.45`, `billingType: "UNDEFINED"`, `dueDate` no formato `2006-01-02`, `externalReference`, header `access_token`, e devolve `Charge{ID, PaymentURL}` a partir de `id` e `invoiceUrl`; resposta 400 vira erro com a mensagem do Asaas; `CancelCharge` faz `DELETE /v3/payments/{id}`; `ParseWebhook` com o header de token certo devolve `Event` e com token errado ou ausente devolve `ErrUnauthorized`. Usar exatamente os nomes de campo e o header observados na Task 1.
- [ ] **Step 2: Rodar `go test ./pkg/payment/... -v`.** Expected: FAIL.
- [ ] **Step 3: Implementar o cliente** (`net/http` com timeout de 15 s, JSON; centavos→reais via divisão inteira em string, sem `float`).
- [ ] **Step 4: Rodar.** Expected: PASS.
- [ ] **Step 5: Commit** "Cliente do Asaas atrás de uma interface Provider".

---

### Task 6: Clientes de inventário (PlanClient, OrderClient, SetPlan) e injeção

**Files:**
- Create: `inventory/plan.go`, `inventory/order.go`
- Modify: `inventory/user.go` (novos métodos), `application/dependency/dependency.go` (provedores)
- Test: `inventory/plan_test.go`, `inventory/order_test.go`, `inventory/user_plan_test.go`

**Interfaces:**
- Produces:
```go
PlanClient interface {
    TxOperator
    ListAll(ctx context.Context) ([]*ent.Plan, error)
    ListActive(ctx context.Context) ([]*ent.Plan, error) // com períodos ativos carregados
    Get(ctx context.Context, id int) (*ent.Plan, error)
    GetPeriod(ctx context.Context, id int) (*ent.PlanPeriod, error)
    Upsert(ctx context.Context, p *ent.Plan, periods []*ent.PlanPeriod) (*ent.Plan, error)
    Delete(ctx context.Context, id int) error // erro se houver usuário usando o plano
}
OrderClient interface {
    TxOperator
    Create(ctx context.Context, a *NewOrderArgs) (*ent.Order, error)
    GetByID(ctx context.Context, id int) (*ent.Order, error)
    GetByAsaasID(ctx context.Context, asaasID string) (*ent.Order, error)
    PendingByUser(ctx context.Context, uid int) (*ent.Order, error) // nil, nil se não houver
    SetStatus(ctx context.Context, id int, s order.Status) (*ent.Order, error)
    SetCharge(ctx context.Context, id int, asaasID, url string) (*ent.Order, error)
    ListByUser(ctx context.Context, uid int) ([]*ent.Order, error)
    List(ctx context.Context, a *ListOrderParameters) (*ListOrderResult, error) // filtro por status e usuário, paginação como ListGroups
    ExpirePendingBefore(ctx context.Context, t time.Time) ([]*ent.Order, error) // devolve os que mudou
}
// em UserClient:
SetPlan(ctx context.Context, uid int, a SetPlanArgs) (*ent.User, error)
ListPlanExpiringBetween(ctx context.Context, from, to time.Time) ([]*ent.User, error)
ListPlanExpiredBefore(ctx context.Context, t time.Time) ([]*ent.User, error)
// SetPlanArgs: GroupID *int; PlanID, OrderID *int; ExpiresAt *time.Time; PreviousGroupID *int; ClearPlan bool
```
`dependency.Dep` ganha `PlanClient() inventory.PlanClient` e `OrderClient() inventory.OrderClient`, seguindo o padrão de `GroupClient()`.

- [ ] **Step 1: Escrever os testes** com `enttest`: `PendingByUser` devolve nil sem pedido e o pedido quando existe; `SetStatus` troca o status; `ExpirePendingBefore` expira só pedidos `pending` com `due_date` anterior e devolve exatamente esses; `ListPlanExpiringBetween` e `ListPlanExpiredBefore` ignoram usuários com `plan_expires_at` nulo; `SetPlan` com `ClearPlan: true` zera `plan_id`, `plan_order_id`, `plan_expires_at` e `previous_group_id`; `Plan.Delete` falha com usuário vinculado.
- [ ] **Step 2: Rodar `go test ./inventory -run 'Plan|Order' -v`.** Expected: FAIL.
- [ ] **Step 3: Implementar os clientes** seguindo `inventory/group.go` (construtor `NewPlanClient(client *ent.Client) PlanClient`, `NewOrderClient`, e `SetClient`/`GetClient` para `TxOperator`), e os provedores em `dependency.go`.
- [ ] **Step 4: Rodar `go test ./inventory/... && go build ./...`.** Expected: PASS.
- [ ] **Step 5: Commit** "Clientes de plano e pedido; SetPlan no usuário".

---

### Task 7: Serviço de cobrança — cotação e checkout

**Files:**
- Create: `pkg/billing/service.go`, `pkg/billing/checkout.go`, `pkg/billing/fake_provider_test.go`
- Test: `pkg/billing/checkout_test.go`

**Interfaces:**
- Consumes: Tasks 3, 5, 6.
- Produces:
```go
type Deps struct {
    Users    inventory.UserClient
    Groups   inventory.GroupClient
    Plans    inventory.PlanClient
    Orders   inventory.OrderClient
    Provider payment.Provider
    Settings setting.Provider
    Mail     func(ctx context.Context, to, subject, body string) error
    Now      func() time.Time
}
type Service interface {
    Quote(ctx context.Context, u *ent.User, planID, periodID int) (*Quote, error)
    Checkout(ctx context.Context, u *ent.User, r CheckoutRequest) (*CheckoutResult, error)
    Grant(ctx context.Context, orderID int) error
    Revoke(ctx context.Context, orderID int) error
    RunLifecycle(ctx context.Context) error
}
func NewService(d Deps) Service
type Quote struct{ PriceCents, CreditCents, ChargeCents int64; Free bool; Kind order.Kind }
type CheckoutRequest struct{ PlanID, PeriodID int; Name, TaxID, Phone string }
type CheckoutResult struct{ OrderID int; PaymentURL string; ChargeCents int64; Free bool }
```
`Kind`: `renewal` quando o usuário já está no mesmo plano; `change` quando está em outro plano pago ativo; `new` caso contrário. Crédito só existe em `change`.

- [ ] **Step 1: Escrever testes com um `fakeProvider`** (guarda chamadas) e `enttest`: (a) usuário sem plano: `Quote` = preço cheio, `Kind=new`; (b) mesmo plano com 10 dias sobrando de 30: `Kind=renewal`, crédito 0; (c) plano diferente com pedido vigente de R$ 100,00 e 10 de 30 dias sobrando: crédito 3333, `Kind=change`; (d) crédito ≥ preço novo: `Free=true` e `Checkout` **não** chama o provedor e já concede o plano; (e) resto menor que o mínimo: cobra 500; (f) segundo `Checkout` com pedido `pending` cancela o primeiro (status `cancelled` e `CancelCharge` chamado); (g) `TaxID` inválido devolve erro de parâmetro e não cria pedido; (h) vencimento enviado ao provedor é `now + billing_due_days`.
- [ ] **Step 2: Rodar `go test ./pkg/billing -run 'Quote|Checkout' -v`.** Expected: FAIL.
- [ ] **Step 3: Implementar `Quote` e `Checkout`.** `Checkout` normaliza o CPF/CNPJ, grava `tax_id`, `phone` e `asaas_customer_id` no usuário (chamando `EnsureCustomer` só se faltar), cria o `Order` `pending` e depois a cobrança, e grava `asaas_payment_id` e `payment_url`. Se a criação da cobrança falhar, o `Order` vai para `cancelled` e o erro sobe.
- [ ] **Step 4: Rodar.** Expected: PASS.
- [ ] **Step 5: Commit** "Cotação e checkout com crédito proporcional".

---

### Task 8: Concessão e estorno por webhook

**Files:**
- Create: `pkg/billing/grant.go`, `routers/controllers/billing_callback.go`
- Modify: `routers/router.go` (rota no grupo `callback`)
- Test: `pkg/billing/grant_test.go`, `routers/controllers/billing_callback_test.go`

**Interfaces:**
- Consumes: Task 7 (`Service.Grant`/`Revoke`), Task 5 (`ParseWebhook`).
- Produces: `POST /api/v4/callback/asaas` (sem login). Eventos `PAYMENT_CONFIRMED` e `PAYMENT_RECEIVED` ⇒ `Grant`; `PAYMENT_REFUNDED` e `PAYMENT_CHARGEBACK_REQUESTED` ⇒ `Revoke`; `PAYMENT_OVERDUE`, `PAYMENT_DELETED` ⇒ marca o pedido `expired`/`cancelled` se ainda `pending`. Qualquer outro evento e cobrança desconhecida ⇒ `200` sem efeito. Token errado ⇒ `401`. Pontos de extensão: `billing.OnActivated(func(ctx context.Context, userID int, planID int))` e `billing.OnExpired(...)`, listas de funções chamadas após ativar e após rebaixar (vazias por padrão), para o projeto 2.

`Grant(orderID)`: dentro de uma transação, se o pedido já é `paid` retorna sem fazer nada; senão marca `paid`, calcula o novo vencimento (`kind=renewal` ⇒ `NextExpiry(user.plan_expires_at, now, months)`; `new`/`change` ⇒ `AddMonths(now, months)`), grava `period_start`/`period_end`, move o usuário para o grupo do plano via `SetPlan` (gravando `PreviousGroupID` só se o usuário não tinha plano ativo) e dispara `OnActivated` e o e-mail de pagamento confirmado. `Revoke(orderID)`: só para pedidos `paid`; marca `refunded`, tira `months` do vencimento com `AddMonths(exp, -months)`; se o vencimento resultante for `<= now`, rebaixa na hora (mesma rotina da Task 9).

- [ ] **Step 1: Escrever os testes de `Grant`:** (a) pedido `new` pago: grupo do plano, vencimento = agora + meses, `previous_group_id` = grupo anterior; (b) **o mesmo `Grant` duas vezes concede uma vez só**; (c) renovação com plano ativo soma ao vencimento existente e **não** muda `previous_group_id`; (d) `change` conta a partir de agora e mantém `previous_group_id`; (e) `Revoke` retira os meses e, se zerar, rebaixa.
- [ ] **Step 2: Escrever os testes do controller com `httptest`** (padrão de `routers/controllers/callback_test.go`): token errado ⇒ 401; `PAYMENT_RECEIVED` seguido de `PAYMENT_CONFIRMED` da mesma cobrança ⇒ concessão única; cobrança desconhecida ⇒ 200 sem efeito.
- [ ] **Step 3: Rodar `go test ./pkg/billing ./routers/controllers -run 'Grant|Asaas' -v`.** Expected: FAIL.
- [ ] **Step 4: Implementar `Grant`, `Revoke`, o controller e a rota** em `v4.Group("callback")`, sem `LoginRequired`.
- [ ] **Step 5: Rodar.** Expected: PASS.
- [ ] **Step 6: Commit** "Webhook do Asaas: concessão idempotente e estorno".

---

### Task 9: Ciclo de vida (renovação, expiração, rebaixamento) e e-mails

**Files:**
- Create: `pkg/billing/lifecycle.go`, `pkg/billing/mails.go`
- Modify: `application/application.go` (registrar o cron perto da linha 97), `service/basic/site.go` não (já feito na Task 4)
- Test: `pkg/billing/lifecycle_test.go`, `pkg/billing/mails_test.go`

**Interfaces:**
- Consumes: Tasks 6, 7, 8.
- Produces: `(*service).RunLifecycle(ctx)`. Registro: `crontab.Register(setting.CronTypeBilling, func(ctx context.Context){ ... })`. E-mails em pt-BR (`NewInvoiceMail`, `NewPaidMail`, `NewDowngradeMail`, todos `func(...) (subject, body string)`): fatura nova (com link e valor), pagamento confirmado (com novo vencimento), plano expirado.

`RunLifecycle(now)`: (1) **renovação:** para cada usuário de `ListPlanExpiringBetween(now, now+lead)` sem `PendingByUser`, cria `Order` `renewal` do mesmo plano e período do pedido vigente (`plan_order_id`), `due_date = plan_expires_at`, cria a cobrança, manda e-mail; (2) **expirar pendentes:** `ExpirePendingBefore(now)` e `CancelCharge` de cada um; (3) **rebaixar:** para cada usuário de `ListPlanExpiredBefore(now - grace)` cujo grupo atual ainda é o grupo do plano, volta para `previous_group_id`; se ele for nulo ou o grupo não existir mais, usa `Settings.DefaultGroup`; `SetPlan{ClearPlan:true}`; dispara `OnExpired` e e-mail. Se o grupo atual **não** é o do plano (admin mexeu), só limpa os campos de plano.

- [ ] **Step 1: Escrever testes com relógio injetado e `fakeProvider`:** (a) usuário a 6 dias do vencimento sem pendência ganha uma fatura `renewal`, e rodar de novo **não** cria outra; (b) a 8 dias do vencimento nada acontece; (c) usuário com `plan_expires_at` nulo em grupo pago **nunca** é tocado; (d) 4 dias após o vencimento (dentro da tolerância) continua no grupo pago; (e) 6 dias após: volta ao `previous_group_id`; (f) `previous_group_id` de grupo apagado ⇒ cai no grupo padrão; (g) admin moveu o usuário para outro grupo ⇒ campos de plano limpos e **grupo atual preservado**; (h) pedido pendente vencido vira `expired` e a cobrança é cancelada no provedor; (i) cada e-mail é enviado uma vez.
- [ ] **Step 2: Rodar `go test ./pkg/billing -run 'Lifecycle|Mail' -v`.** Expected: FAIL.
- [ ] **Step 3: Implementar `RunLifecycle` e os e-mails**, construindo o corpo com `text/template` e o `commonContext` de `pkg/email/template.go` (nome do site e URL) para ficar na marca configurada.
- [ ] **Step 4: Registrar o cron** em `application/application.go` e confirmar nos logs de inicialização a linha `Cron task billing started`.
- [ ] **Step 5: Rodar `go test ./pkg/billing -v`.** Expected: PASS.
- [ ] **Step 6: Commit** "Ciclo de vida da assinatura: renovação, expiração e rebaixamento".

---

### Task 10: API de admin e do usuário

**Files:**
- Create: `service/admin/plan.go`, `service/admin/order.go`, `service/billing/user.go`, `routers/controllers/billing.go`
- Modify: `routers/router.go` (rotas), `application/dependency/dependency.go` (`BillingService(ctx) billing.Service`, `PaymentProvider(ctx) payment.Provider` construído com `Settings.Billing`)
- Test: `service/admin/plan_test.go`, `service/billing/user_test.go`

**Interfaces:**
- Consumes: Tasks 6 a 9.
- Produces (todas em JSON, no padrão `FromJSON`/`FromQuery` do `router.go`):
  - Admin (`admin.Group("billing")`, escrita exige `ScopeAdminWrite`): `POST /plan/list`, `POST /plan` (upsert de plano com períodos), `DELETE /plan/:id`, `POST /order/list` (filtros `status`, `user_id`, paginação), `POST /order/:id/mark-paid` (chama `Grant`), `POST /order/:id/cancel` (só `pending`; cancela no provedor), `POST /test` (chama `Provider.Ping` e devolve ok ou a mensagem de erro).
  - Usuário (`auth.Group("billing")`): `GET /plans` (planos ativos com períodos), `POST /quote` `{plan_id, period_id}`, `POST /checkout` `{plan_id, period_id, name, tax_id, phone}`, `GET /me` `{plan, expires_at, grace_ends_at, group_name, capacity}`, `GET /orders`.
- `mark-paid` e `cancel` registram quem agiu no log.

- [ ] **Step 1: Escrever testes de serviço:** `POST /plan` com período de preço negativo ou `months <= 0` devolve erro de parâmetro; plano com `group_id` inexistente devolve erro; `Delete` de plano em uso devolve erro; `cancel` em pedido `paid` devolve erro; `GET /me` de usuário sem plano devolve `plan: null` e nunca expõe `tax_id` inteiro (só os 3 últimos dígitos).
- [ ] **Step 2: Rodar `go test ./service/admin ./service/billing -v`.** Expected: FAIL.
- [ ] **Step 3: Implementar os serviços, controllers e rotas;** `GET /plans` e `GET /me` só funcionam com `shop_nav_enabled=1`, senão `404`.
- [ ] **Step 4: Rodar `go test ./... ` (as falhas pré-existentes da Task 0 podem ficar) e `go vet ./...`.** Expected: nenhuma falha nova.
- [ ] **Step 5: Commit** "API de planos, pedidos e checkout".

---

### Task 11: Tela de admin — Asaas, planos e pedidos

**Files:**
- Create: `assets/src/api/billing.ts`, `assets/src/component/Admin/Order/OrderList.tsx`, `assets/src/component/Admin/Settings/VAS/PlanDialog.tsx`
- Modify: `assets/src/component/Admin/Settings/VAS/VAS.tsx`, `PaymentProviders.tsx`, `GroupProducts.tsx` (stubs viram funcionais, sem o `ProDialog`/`ProChip` nos blocos que passam a existir), `assets/src/component/Admin/AdminBundle.tsx` e `assets/src/router/index.tsx` (rota `/admin/payment` → `OrderList`), `assets/public/locales/pt-BR/dashboard.json` e `en-US/dashboard.json`

**Interfaces:**
- Consumes: Task 10 (rotas admin).
- Produces: em `billing.ts`, funções tipadas com o padrão de `api/dashboard.ts`: `listPlans`, `upsertPlan`, `deletePlan`, `listOrders`, `markOrderPaid`, `cancelOrder`, `testAsaas`. Tela de provedor: campos chave de API (campo de senha; vazio/`********` = não alterar), ambiente (sandbox/produção), token do webhook, URL do webhook para copiar (`<site>/api/v4/callback/asaas`), botão "Testar conexão", e os dias de antecedência, tolerância e vencimento, mais o mínimo em reais. Tela de planos: lista com nome, grupo, períodos e preços em R$ (campo em reais, convertido em centavos), diálogo para criar e editar com períodos dinâmicos. Tela de pedidos: tabela com filtro por status e ações "marcar como pago" e "cancelar" com confirmação.

- [ ] **Step 1: Escrever `billing.ts` e as telas**, reaproveitando `SettingForm`, `NoMarginHelperText` e os componentes de `Admin/Group` como referência de lista e diálogo.
- [ ] **Step 2: Verificar tipos e lint:** em `assets/`, `npm run build-prod` e `npm run lint`. Expected: sem erros novos em relação à Task 0.
- [ ] **Step 3: Verificar no navegador** (backend e front-end em dev, conforme `rodar-dev.md`): configurar a chave de sandbox, "Testar conexão" ⇒ sucesso; criar plano "Básico" com períodos de 1, 6 e 12 meses; recarregar a página e ver tudo persistido; a chave aparece como `********`.
- [ ] **Step 4: Commit** "Telas de admin para Asaas, planos e pedidos".

---

### Task 12: Telas do usuário — planos, assinatura e faturas

**Files:**
- Create: `assets/src/component/Pages/Billing/Plans.tsx`, `MySubscription.tsx`, `CheckoutDialog.tsx`, `Invoices.tsx`
- Modify: `assets/src/router/index.tsx` (rota `/billing`), `assets/src/component/Frame/NavBar/PageNavigation.tsx` (item "Planos" quando `shop_nav_enabled`), locales `pt-BR/application.json` e `en-US/application.json`

**Interfaces:**
- Consumes: Task 10 (rotas do usuário), `api/billing.ts` (acrescentar `getPlans`, `quote`, `checkout`, `getMe`, `getMyOrders`).
- Produces: página `/billing` com (1) cartão do plano atual (nome, vencimento, aviso "em tolerância até DD/MM"), barra de uso da cota (dados de `capacity`), (2) cartões de plano com seletor de período e preço em R$, o plano gratuito como cartão sem preço, (3) diálogo de checkout que mostra a cotação (preço, crédito, total) e pede nome, CPF/CNPJ (máscara e validação) e telefone só se faltarem, e ao confirmar abre `payment_url` em nova aba; plano gratuito não tem botão. Fatura gratuita (`free`) conclui sem abrir link. (4) histórico de faturas com status e link para as pendentes.

- [ ] **Step 1: Escrever as páginas e o diálogo;** validação de CPF/CNPJ no cliente com a mesma regra da Task 3 (função pura em `assets/src/util/taxid.ts`).
- [ ] **Step 2: `npm run build-prod` e `npm run lint`.** Expected: sem erros novos.
- [ ] **Step 3: Verificar no navegador:** com `shop_nav_enabled` ligado em admin, o item aparece; sem ele, some e `/billing` mostra "não encontrado"; checkout com CPF inválido mostra erro sem chamar a API.
- [ ] **Step 4: Commit** "Telas do usuário: planos, assinatura e faturas".

---

### Task 13: Teste ponta a ponta no sandbox e fechamento

**Files:**
- Create: `docs/superpowers/notes/e2e-asaas.md` (resultado de cada cenário)

**Interfaces:**
- Consumes: tudo.

- [ ] **Step 1: Subir backend e front-end em dev, expor o webhook por túnel,** cadastrar a URL e o token no painel do sandbox do Asaas e na tela de admin.
- [ ] **Step 2: Executar e anotar o resultado de cada cenário:** compra nova por Pix (grupo muda e vencimento correto); compra nova por cartão; mesmo evento reenviado (concede uma vez); renovação com plano ativo (soma ao vencimento); troca Básico→Pro com crédito (cobrança abatida, grupo muda na hora); troca com crédito maior que o preço (sem cobrança); pedido pendente sem pagamento (expira e a cobrança é cancelada); reembolso no sandbox (tempo retirado); vencimento + tolerância (rebaixa sem apagar arquivos; usuário acima da cota não consegue novo upload mas baixa os arquivos); usuário sem `plan_expires_at` em grupo pago (nunca rebaixado).
- [ ] **Step 3: Rodar a verificação completa:** `go vet ./...`, `go test ./...`, `npm run build-prod`, `npm run lint`. Expected: nenhuma falha nova em relação à Task 0.
- [ ] **Step 4: Escrever em `docs/superpowers/notes/e2e-asaas.md` o que passou, o que falhou e o que ficou para depois,** e commit "Teste ponta a ponta do projeto 1".
