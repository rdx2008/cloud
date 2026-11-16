# Teste ponta a ponta — projeto 1 (2026-11-16)

Ambiente: app inteiro rodando localmente (binário Go com o front-end embutido, SQLite, porta 5212), usado pelo navegador.
**Sem a chave do sandbox do Asaas**, então tudo que depende do Asaas de verdade ficou pendente.

## Passou (verificado no app rodando)

| Cenário | Resultado |
|---|---|
| Configurações de cobrança salvas e recarregadas | Chave de API e token do webhook voltam como `********`; chave de ambiente e a opção de mostrar a página de planos persistem |
| Cadastro de plano com 2 períodos (1 mês R$ 19,90; 12 meses R$ 199,00) | Salvo e listado com grupo e status |
| Item "Planos" no menu e página `/billing` | Só aparece com a opção ligada; mostra plano atual, barra de cota, cartão gratuito e cartão do plano com seletor de período |
| Checkout: cotação e validação de CPF | Cotação correta (R$ 19,90); CPF inválido barra no navegador, sem chamada à API |
| Admin → Pagamentos | Lista o pedido, filtra por status |
| "Marcar como pago" | Pedido virou pago; usuário trocou de grupo (cota de 1 TB para 1 GB), plano ativo até +1 mês, grupo de origem guardado |
| `/billing` depois do pagamento | Plano atual, vencimento, fatura "Pago", botão "Renovar" |
| Cron de cobrança no app real (ajustado para 1 minuto) | Com o plano vencido há 10 dias (tolerância 5), o usuário voltou ao grupo de origem e os campos de plano foram limpos |
| Webhook `POST /api/v4/callback/asaas` | Sem token ou token errado: 401; token certo e cobrança desconhecida: 200 sem efeito; corpo inválido: 400 |
| Testes automatizados | `go test` de `pkg/billing`, `pkg/payment`, `inventory`, `service`, `routers/controllers` verdes |

## Pendente (precisa da chave do sandbox do Asaas)

- Spike da Tarefa 1: confirmar que uma cobrança de tipo livre (`UNDEFINED`) deixa pagar por Pix **ou** cartão; nomes reais do header do webhook e dos eventos; valor mínimo de cobrança; se CPF/CNPJ é obrigatório; formato de `invoiceUrl`.
- Compra nova por Pix e por cartão com pagamento real no sandbox.
- Webhook real (túnel) e reenvio do mesmo evento.
- Renovação: geração da fatura 7 dias antes e e-mail.
- Troca de plano com desconto cobrada de verdade.
- Reembolso no sandbox retirando o tempo.
- Cancelamento da cobrança no Asaas ao substituir um pedido pendente.

## Observações

- Quem compra um plano é movido para o grupo do plano. Um **administrador** que compre um plano perde o grupo de administrador até o plano acabar (ao acabar volta ao grupo de origem). Contas de administração não devem comprar planos.
- E-mail depende do SMTP configurado no Cloudreve; sem SMTP os avisos não saem (não há erro para o usuário).
