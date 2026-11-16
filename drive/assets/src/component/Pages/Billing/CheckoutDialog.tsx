import { LoadingButton } from "@mui/lab";
import { Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from "@mui/material";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { checkoutBilling, MeDto, PeriodDto, PlanDto, quoteBilling, QuoteDto } from "../../../api/billing.ts";
import { useAppDispatch } from "../../../redux/hooks.ts";
import { formatBRL } from "../../../util/money.ts";
import { normalizeTaxId } from "../../../util/taxid.ts";
import { DenseFilledTextField } from "../../Common/StyledComponents.tsx";

export interface CheckoutDialogProps {
  open: boolean;
  plan: PlanDto | null;
  period: PeriodDto | null;
  me: MeDto | null;
  onClose: () => void;
  /** Called after the order exists; message is set when the plan was activated at once. */
  onDone: (message?: string) => void;
}

const CheckoutDialog = ({ open, plan, period, me, onClose, onDone }: CheckoutDialogProps) => {
  const { t } = useTranslation("application");
  const dispatch = useAppDispatch();
  const [quote, setQuote] = useState<QuoteDto | null>(null);
  const [name, setName] = useState("");
  const [taxId, setTaxId] = useState("");
  const [phone, setPhone] = useState("");
  const [taxError, setTaxError] = useState(false);
  const [nameError, setNameError] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const hasStoredTaxId = !!me?.tax_id;

  useEffect(() => {
    if (!open || !plan || !period) {
      return;
    }
    setQuote(null);
    setTaxError(false);
    setNameError(false);
    setTaxId("");
    setName("");
    setPhone("");
    dispatch(quoteBilling(plan.id as number, period.id as number)).then(setQuote);
  }, [open, plan, period]);

  const onSubmit = () => {
    if (!plan || !period || !quote) {
      return;
    }

    let normalized: string | undefined;
    if (!quote.free && (taxId !== "" || !hasStoredTaxId)) {
      const digits = normalizeTaxId(taxId);
      if (!digits) {
        setTaxError(true);
        return;
      }
      normalized = digits;
    }
    if (!quote.free && !hasStoredTaxId && name.trim() === "") {
      setNameError(true);
      return;
    }

    setSubmitting(true);
    dispatch(
      checkoutBilling({
        plan_id: plan.id as number,
        period_id: period.id as number,
        name: name.trim() || undefined,
        tax_id: normalized,
        phone: phone.trim() || undefined,
      }),
    )
      .then((res) => {
        if (res.payment_url) {
          window.open(res.payment_url, "_blank", "noopener");
        }
        onDone(res.free ? t("billing.activated") : undefined);
        onClose();
      })
      .finally(() => setSubmitting(false));
  };

  const row = (label: string, value: string, bold = false) => (
    <Box sx={{ display: "flex", justifyContent: "space-between" }}>
      <Typography fontWeight={bold ? 600 : 400}>{label}</Typography>
      <Typography fontWeight={bold ? 600 : 400}>{value}</Typography>
    </Box>
  );

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>{t("billing.checkoutTitle")}</DialogTitle>
      <DialogContent>
        {plan && period && (
          <Stack spacing={2} sx={{ mt: 1 }}>
            <Typography variant="subtitle1" fontWeight={600}>
              {plan.name} · {t("billing.monthsLabel", { count: period.months })}
            </Typography>
            {quote && (
              <Stack spacing={0.5}>
                {row(t("billing.quotePrice"), formatBRL(quote.price_cents))}
                {quote.credit_cents > 0 && row(t("billing.quoteCredit"), `- ${formatBRL(quote.credit_cents)}`)}
                {row(t("billing.quoteTotal"), formatBRL(quote.charge_cents), true)}
                {quote.free && <Typography color="success.main">{t("billing.quoteFree")}</Typography>}
                {quote.forfeited_cents > 0 && (
                  <Typography color="warning.main">
                    {t("billing.quoteForfeit", { value: formatBRL(quote.forfeited_cents) })}
                  </Typography>
                )}
              </Stack>
            )}
            {quote && !quote.free && (
              <>
                <DenseFilledTextField
                  label={t("billing.name")}
                  required={!hasStoredTaxId}
                  value={name}
                  error={nameError}
                  onChange={(e) => {
                    setName(e.target.value);
                    setNameError(false);
                  }}
                />
                <DenseFilledTextField
                  label={t("billing.taxId")}
                  required={!hasStoredTaxId}
                  value={taxId}
                  error={taxError}
                  helperText={
                    taxError
                      ? t("billing.taxIdInvalid")
                      : hasStoredTaxId
                        ? t("billing.taxIdSaved", { taxId: me?.tax_id })
                        : undefined
                  }
                  onChange={(e) => {
                    setTaxId(e.target.value);
                    setTaxError(false);
                  }}
                />
                <DenseFilledTextField
                  label={t("billing.phone")}
                  value={phone}
                  onChange={(e) => setPhone(e.target.value)}
                />
                <Typography variant="body2" color="text.secondary">
                  {t("billing.payNote")}
                </Typography>
              </>
            )}
          </Stack>
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={submitting}>
          {t("billing.cancel")}
        </Button>
        <LoadingButton variant="contained" loading={submitting} disabled={!quote} onClick={onSubmit}>
          {quote?.free ? t("billing.confirmFree") : t("billing.confirm")}
        </LoadingButton>
      </DialogActions>
    </Dialog>
  );
};

export default CheckoutDialog;
