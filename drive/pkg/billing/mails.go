package billing

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
)

type mailData struct {
	Site, SiteURL string
	Nick, Plan    string
	Amount        string
	Due, Expires  string
	URL           string
}

const mailLayout = `<div style="font-family:Arial,Helvetica,sans-serif;max-width:560px;margin:auto;color:#222">
<h2 style="margin-bottom:4px">{{.Site}}</h2>
<p>Olá, {{.Nick}}.</p>
%s
<p style="color:#777;font-size:12px">Esta é uma mensagem automática de {{.Site}} ({{.SiteURL}}).</p>
</div>`

var (
	invoiceTmpl = template.Must(template.New("invoice").Parse(fmt.Sprintf(mailLayout, `<p>A fatura do seu plano <b>{{.Plan}}</b> no valor de <b>{{.Amount}}</b> vence em <b>{{.Due}}</b>.</p>
<p><a href="{{.URL}}" style="background:#1565c0;color:#fff;padding:10px 18px;border-radius:6px;text-decoration:none">Pagar agora</a></p>
<p>Se o botão não abrir, copie este endereço: {{.URL}}</p>
<p>Você pode pagar por Pix ou cartão.</p>`)))

	paidTmpl = template.Must(template.New("paid").Parse(fmt.Sprintf(mailLayout, `<p>Recebemos o seu pagamento. O plano <b>{{.Plan}}</b> está ativo até <b>{{.Expires}}</b>.</p>`)))

	downgradeTmpl = template.Must(template.New("downgrade").Parse(fmt.Sprintf(mailLayout, `<p>O plano <b>{{.Plan}}</b> expirou e a sua conta voltou ao plano gratuito.</p>
<p>Seus arquivos continuam guardados. Para voltar ao plano, acesse {{.SiteURL}}.</p>`)))
)

func formatDate(t time.Time) string { return t.Format("02/01/2006") }

// formatBRL formats integer cents as Brazilian reais ("R$ 1.234,56").
func formatBRL(cents int64) string {
	reais := fmt.Sprint(cents / 100)
	var groups []string
	for len(reais) > 3 {
		groups = append([]string{reais[len(reais)-3:]}, groups...)
		reais = reais[:len(reais)-3]
	}
	groups = append([]string{reais}, groups...)
	return fmt.Sprintf("R$ %s,%02d", strings.Join(groups, "."), cents%100)
}

func (s *service) render(ctx context.Context, t *template.Template, d mailData) string {
	d.Site = s.d.Settings.SiteBasic(ctx).Name
	d.SiteURL = s.d.Settings.SiteURL(ctx).String()
	var buf bytes.Buffer
	if err := t.Execute(&buf, d); err != nil {
		s.d.Warn("failed to render billing mail: %s", err)
		return ""
	}
	return buf.String()
}

func (s *service) invoiceMail(ctx context.Context, nick, plan string, amountCents int64, due time.Time, payURL string) (string, string) {
	body := s.render(ctx, invoiceTmpl, mailData{Nick: nick, Plan: plan, Amount: formatBRL(amountCents), Due: formatDate(due), URL: payURL})
	return fmt.Sprintf("Fatura do plano %s: vence em %s", plan, formatDate(due)), body
}

func (s *service) paidMail(ctx context.Context, nick, plan string, expires time.Time) (string, string) {
	body := s.render(ctx, paidTmpl, mailData{Nick: nick, Plan: plan, Expires: formatDate(expires)})
	return fmt.Sprintf("Pagamento confirmado: plano %s", plan), body
}

func (s *service) downgradeMail(ctx context.Context, nick, plan string) (string, string) {
	body := s.render(ctx, downgradeTmpl, mailData{Nick: nick, Plan: plan})
	return fmt.Sprintf("Seu plano %s expirou", plan), body
}

// send delivers a mail when a mailer is configured. Failures only warn: a lost notice must never
// undo a payment or a downgrade.
func (s *service) send(ctx context.Context, u *ent.User, subject, body string) {
	if s.d.Mail == nil || body == "" {
		return
	}
	if err := s.d.Mail(ctx, u.Email, subject, body); err != nil {
		s.d.Warn("failed to send billing mail to user %d: %s", u.ID, err)
	}
}
