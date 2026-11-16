# Planos e cobrança via Asaas no Cloudreve — design

Data: 2026-11-13 · Projeto 1 de 3 (ver "Contexto maior")

## Intenção e porquê

O dono quer oferecer o Cloudreve (drive self-hosted) como serviço pago no Brasil. Hoje a edição comunitária não cobra nada: o front-end tem só telas vazias de "provedores de pagamento" e "pedidos", e o backend não tem tabelas de plano, pedido ou pagamento (a cobrança é um recurso da edição Pro, fechada). Este projeto constrói a cobrança do zero, sobre o que já existe: o **grupo** de usuários, que já carrega cota (`max_storage`), limite de velocidade, permissões e política de armazenamento.

## Contexto maior

Três projetos independentes, nesta ordem:
1. **Este**: planos e cobrança Asaas.
2. Login único (Cloudreve como provedor OIDC/OAuth) e criação automática de caixa de e-mail no mailcow quando o plano é pago.
3. Integração com o webmail SOGo (botão de arquivos, salvar anexo no drive, anexo pesado vira link), item "E-mail" no menu do Cloudreve e visual comum (base visual do Cloudreve, SOGo reestilizado).

Este documento cobre só o projeto 1, mas não deve fechar portas para os outros (ex.: um evento "plano ativado/expirado" que o projeto 2 possa consumir).

## Objetivos

- Admin cria **planos** com nome, grupo vinculado e uma lista de **períodos** (ex.: 1 mês, 6 meses, 12 meses), cada período com seu preço em reais.
- Usuário escolhe plano e período, e recebe **uma cobrança avulsa** do Asaas (Pix ou cartão, à escolha dele na página de pagamento do Asaas) no valor do período.
- Pagamento confirmado (webhook) coloca o usuário no grupo do plano até o fim do período; pagamentos seguintes **somam** ao vencimento.
- Antes do vencimento o sistema gera a próxima cobrança do mesmo plano e período e avisa por e-mail. Sem pagamento, há prazo de tolerância e depois o usuário volta ao plano gratuito.
- Usuário vê plano atual, vencimento, uso da cota e histórico de faturas. Admin vê pedidos e pode ajustar manualmente.

## Não objetivos

- Não usar o recurso de assinatura do Asaas, nem cobrança automática de cartão (tokenização). Cada período é uma fatura paga pelo cliente.
- Sem boleto, sem outros provedores (Stripe, PayPal etc.) agora. A camada de provedor deve ser fina o bastante para acrescentar outros depois, sem virar um framework.
- Sem cupons, teste grátis, pacotes avulsos de armazenamento e painel financeiro (MRR) neste projeto.
- Sem emissão de nota fiscal.

## Anti-objetivos (seria fracasso mesmo funcionando)

- Apagar ou bloquear acesso a arquivos de quem deixou de pagar ou passou da cota. Rebaixar o plano nunca remove dados; no máximo bloqueia novos uploads.
- Liberar plano por pagamento não confirmado, ou liberar duas vezes pelo mesmo webhook (o webhook do Asaas pode chegar repetido).
- Guardar a chave de API do Asaas em texto puro exposto ao front-end.

## Restrições

- Backend Go (módulo `github.com/cloudreve/Cloudreve/v4`, Go 1.26), ORM `ent` (schemas em `ent/schema`, código gerado e migração), front-end React/Vite/MUI/Redux em repositório separado (`frontend-master`, que entra em `assets/` no build).
- O Go ainda **não está instalado** na máquina; o front-end usa o Node 24 já instalado.
- Licença GPL-3: ao distribuir ou oferecer a versão modificada a terceiros, manter a licença e disponibilizar o código-fonte.
- Os pontos de extensão já existentes no front-end (menu "Pedidos" em `/admin/payment`, página `Settings/VAS`, flag `shop_nav_enabled`, tipos de evento `payment_*`) devem ser reaproveitados em vez de duplicados. O backend não define nada disso hoje.
- O Cloudreve já tem fila de tarefas e cron (`pkg/queue`, `pkg/crontab`) e envio de e-mail (`pkg/email`); usar esses em vez de criar mecanismos novos.

## Abordagens consideradas

1. **Cobrança avulsa por período, vencimento controlado pelo Cloudreve (escolhida).** O Cloudreve guarda plano, pedido e data de vencimento; o Asaas só cobra. Prós: é exatamente o que o dono pediu, períodos livres (2, 6, 18 meses) sem depender dos ciclos fixos do Asaas, lógica de vencimento em um lugar só. Contras: o Cloudreve precisa gerar a próxima fatura e lidar com atraso.
2. **Assinatura nativa do Asaas.** Menos código, mas o dono recusou, e os ciclos são fixos.
3. **Camada genérica de provedores de pagamento desde já.** Mais flexível para o futuro, mas é trabalho sem uso agora. Fica como interface pequena (`PaymentProvider`) com uma única implementação.

Escolhida pelo dono: a 1.

## Desenho

**Modelo de dados (novos schemas ent):**
- `Plan`: nome, descrição, `group_id` (grupo aplicado enquanto ativo), ativo/inativo, ordem de exibição.
- `PlanPeriod`: `plan_id`, duração em meses, preço em centavos, ativo.
- `Order`: usuário, plano, período, valor, status (`pending`, `paid`, `expired`, `cancelled`), id da cobrança no Asaas, link de pagamento, forma de pagamento usada, datas (criação, pagamento, vencimento da fatura).
- No `User`: `plan_expires_at` e `previous_group_id` (grupo para onde voltar). O plano gratuito é o grupo padrão do sistema.
- Chave do Asaas, ambiente (sandbox/produção) e token do webhook ficam nas configurações do sistema (tabela `Setting`), editáveis na tela de admin; a chave nunca é devolvida inteira ao front-end.

**Fluxo:**
1. Usuário escolhe plano e período, e o backend cria (ou reaproveita) o cliente no Asaas e uma cobrança com o valor do período, tipo de cobrança que deixa o cliente escolher Pix ou cartão. Grava um `Order` pendente e devolve o link.
2. Webhook do Asaas (autenticado pelo token configurado) recebe `PAYMENT_CONFIRMED` / `PAYMENT_RECEIVED`. De forma idempotente (por id da cobrança), marca o pedido como pago, move o usuário para o grupo do plano e define `plan_expires_at` como o maior entre agora e o vencimento atual, mais a duração.
3. Tarefa periódica: X dias antes do vencimento (padrão 7, configurável) cria o próximo `Order` e avisa por e-mail com o link; após o vencimento, passada a tolerância (padrão 5 dias, configurável), devolve o usuário ao `previous_group_id`. Pedidos pendentes não pagos expiram.
4. Se o rebaixamento deixa o usuário acima da cota do novo grupo, o sistema mantém todos os arquivos e bloqueia só novos uploads (comportamento já existente de cota excedida; confirmar na implementação).

**Telas:**
- Admin: provedor Asaas (chave, ambiente, token do webhook, teste de conexão), planos e períodos, lista de pedidos com filtro e ação manual (marcar como pago, cancelar).
- Usuário: página "Planos" (cartões de plano com seletor de período), "Minha assinatura" com vencimento e uso da cota, histórico de faturas. A página usa a flag `shop_nav_enabled` já existente.

## Decisões do dono

- Asaas com Pix e cartão; sem recurso de assinatura; cobrança por período com o valor total; períodos configuráveis (1, 6, 12 meses ou outros).
- **Troca de plano com um ativo (upgrade ou downgrade): o tempo que sobrou vira desconto.** Crédito = valor pago do pedido vigente ÷ dias do período × dias restantes. O preço do novo plano/período é cobrado já abatido (respeitando o valor mínimo de cobrança do Asaas, que acredito ser R$ 5,00, a confirmar na documentação; se o crédito cobrir tudo, o plano troca sem cobrança). Ao pagar, o usuário muda de grupo na hora e o novo vencimento conta a partir de agora. Comprar o mesmo plano soma ao vencimento, sem desconto. Consequência no modelo: o `Order` guarda valor pago, início e fim do período concedido, para o cálculo e para reembolsos.
- White-label: nível do super admin (marca da plataforma inteira) e personalização leve por cliente (opção "a": o cliente personaliza a própria área, por exemplo o logo nas páginas de compartilhamento dele). Multi-empresa com domínios e usuários isolados (revenda) fica **fora** do escopo. Isso pertence aos projetos 2 e 3, não a este.
- Um só repositório git (`drive/`, `mail/`, `bridge/`, `deploy/`, `docs/`), com o mailcow sem alterações no código dele, só configuração e tema. Criado ao iniciar a implementação.
- Projeto separado do app de assinaturas (Laravel) por enquanto.
- Ordem dos projetos: cobrança, depois login único e e-mail, depois integração do webmail.

## Minhas decisões (para o dono conferir)

- Pix e cartão numa única cobrança de tipo livre, para o cliente escolher na página do Asaas, em vez de duas cobranças separadas.
- Antecedência da nova fatura de 7 dias e tolerância de 5 dias, ambas configuráveis.
- Valores em centavos inteiros e moeda fixa em BRL.
- Pagamento adiantado soma ao vencimento atual em vez de substituir.
- Reaproveitar fila, cron e e-mail existentes.
- **Tolerância:** durante os 5 dias após o vencimento o usuário mantém o plano pago; o rebaixamento só ocorre depois.
- **Usuários existentes:** `plan_expires_at` nulo significa "sem vencimento, nunca mexer". O job de rebaixamento só atua em quem tem vencimento definido. A página de planos mostra o plano gratuito como um cartão sem preço.
- **`previous_group_id`:** gravado só na primeira ativação (quando o usuário ainda não tem plano pago ativo); renovações não o sobrescrevem. Se um admin mover manualmente um usuário pagante para outro grupo, o vencimento continua valendo, mas o job só rebaixa se o grupo atual ainda for o do plano.
- **Ações manuais do admin:** "marcar como pago" executa a mesma concessão do webhook (sem cobrança no Asaas). "Cancelar" afeta só pedidos pendentes. Reembolso ou chargeback recebido pelo webhook (`PAYMENT_REFUNDED`, `PAYMENT_CHARGEBACK_REQUESTED`) marca o pedido como `refunded` e **retira o tempo concedido por aquele pedido**.
- **Vencimento enviado ao Asaas:** compra nova vence em 3 dias; renovação vence na data de expiração do plano. Um usuário tem no máximo um pedido pendente por vez; o job de renovação não cria outro se já existir um. Pedido pendente vencido vira `expired` e a cobrança é cancelada no Asaas.
- **Dados do cliente no Asaas:** nome, CPF/CNPJ e telefone são pedidos no primeiro checkout e guardados no usuário (novo campo), com validação de CPF/CNPJ.
- **E-mails:** pt-BR; avisos de nova fatura, pagamento confirmado e rebaixamento. Cada um dispara também um evento interno ("plano ativado/expirado") para o projeto 2 usar.
- **Cota excedida:** já tratada no código. O upload reserva espaço de forma atômica e falha com `ErrInsufficientCapacity` se faltar cota; arquivos existentes não são tocados. Nada novo a construir aí.
- **Primeiro passo técnico:** validar no sandbox do Asaas que uma cobrança de tipo livre permite Pix ou cartão e que os eventos `PAYMENT_CONFIRMED` (cartão) e `PAYMENT_RECEIVED` (Pix) não concedem em dobro. Se não valer, cai para uma cobrança com forma de pagamento escolhida antes do checkout.

## Deixado para quem for construir

- Nomes exatos de campos, rotas e ordem das migrações.
- Texto das telas e traduções (pt-BR no mínimo; o front-end já usa i18n).
- Como testar sem o Go instalado hoje (instalar Go é o primeiro passo) e uso do sandbox do Asaas para testes ponta a ponta.
- Detalhes do contrato da API e do webhook do Asaas, a conferir na documentação oficial deles na hora de implementar.
