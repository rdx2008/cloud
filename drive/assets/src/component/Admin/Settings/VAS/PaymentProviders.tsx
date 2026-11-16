import { LoadingButton } from "@mui/lab";
import { Box, FormControl, FormControlLabel, InputAdornment, MenuItem, Stack, Switch, Typography } from "@mui/material";
import { useContext, useState } from "react";
import { useTranslation } from "react-i18next";
import { adminTestPayment } from "../../../../api/billing.ts";
import { useAppDispatch } from "../../../../redux/hooks.ts";
import { DenseFilledTextField, SecondaryButton } from "../../../Common/StyledComponents.tsx";
import SettingForm from "../../../Pages/Setting/SettingForm.tsx";
import { NoMarginHelperText, SettingSection, SettingSectionContent } from "../Settings.tsx";
import { SettingContext } from "../SettingWrapper.tsx";

/** Setting keys the billing tab reads and writes. */
export const BillingSettingKeys = [
  "asaas_api_key",
  "asaas_env",
  "asaas_webhook_token",
  "billing_renew_lead_days",
  "billing_grace_days",
  "billing_due_days",
  "billing_min_charge_cents",
  "shop_nav_enabled",
];

const PaymentProviders = () => {
  const { t } = useTranslation("dashboard");
  const dispatch = useAppDispatch();
  const { values, setSettings } = useContext(SettingContext);
  const [testing, setTesting] = useState(false);
  const [testOk, setTestOk] = useState(false);

  const webhookUrl = `${window.location.origin}/api/v4/callback/asaas`;

  const onTest = () => {
    setTesting(true);
    setTestOk(false);
    dispatch(adminTestPayment())
      .then(() => setTestOk(true))
      .finally(() => setTesting(false));
  };

  const numberField = (key: string, title: string, des: string, min = 0) => (
    <SettingForm title={title} lgWidth={5}>
      <FormControl fullWidth>
        <DenseFilledTextField
          type="number"
          required
          slotProps={{ htmlInput: { min } }}
          value={values[key] ?? ""}
          onChange={(e) => setSettings({ [key]: e.target.value })}
        />
        <NoMarginHelperText>{des}</NoMarginHelperText>
      </FormControl>
    </SettingForm>
  );

  return (
    <SettingSection>
      <Typography variant="h6" gutterBottom>
        {t("billing.providerTitle")}
      </Typography>
      <SettingSectionContent>
        <SettingForm lgWidth={5}>
          <FormControl fullWidth>
            <FormControlLabel
              control={
                <Switch
                  checked={values.shop_nav_enabled === "1"}
                  onChange={(e) => setSettings({ shop_nav_enabled: e.target.checked ? "1" : "0" })}
                />
              }
              label={t("billing.shopEnabled")}
            />
            <NoMarginHelperText>{t("billing.shopEnabledDes")}</NoMarginHelperText>
          </FormControl>
        </SettingForm>

        <SettingForm title={t("billing.env")} lgWidth={5}>
          <FormControl fullWidth>
            <DenseFilledTextField
              select
              value={values.asaas_env ?? "sandbox"}
              onChange={(e) => setSettings({ asaas_env: e.target.value })}
            >
              <MenuItem value="sandbox">{t("billing.envSandbox")}</MenuItem>
              <MenuItem value="production">{t("billing.envProduction")}</MenuItem>
            </DenseFilledTextField>
            <NoMarginHelperText>{t("billing.envDes")}</NoMarginHelperText>
          </FormControl>
        </SettingForm>

        <SettingForm title={t("billing.apiKey")} lgWidth={5}>
          <FormControl fullWidth>
            <DenseFilledTextField
              type="password"
              autoComplete="off"
              value={values.asaas_api_key ?? ""}
              onChange={(e) => setSettings({ asaas_api_key: e.target.value })}
            />
            <NoMarginHelperText>{t("billing.apiKeyDes")}</NoMarginHelperText>
          </FormControl>
        </SettingForm>

        <SettingForm title={t("billing.webhookToken")} lgWidth={5}>
          <FormControl fullWidth>
            <DenseFilledTextField
              type="password"
              autoComplete="off"
              value={values.asaas_webhook_token ?? ""}
              onChange={(e) => setSettings({ asaas_webhook_token: e.target.value })}
            />
            <NoMarginHelperText>{t("billing.webhookTokenDes")}</NoMarginHelperText>
          </FormControl>
        </SettingForm>

        <SettingForm title={t("billing.webhookUrl")} lgWidth={5}>
          <FormControl fullWidth>
            <DenseFilledTextField
              value={webhookUrl}
              slotProps={{
                input: {
                  readOnly: true,
                  endAdornment: (
                    <InputAdornment position="end">
                      <SecondaryButton size="small" onClick={() => navigator.clipboard.writeText(webhookUrl)}>
                        {t("billing.copy")}
                      </SecondaryButton>
                    </InputAdornment>
                  ),
                },
              }}
            />
            <NoMarginHelperText>{t("billing.webhookUrlDes")}</NoMarginHelperText>
          </FormControl>
        </SettingForm>

        <SettingForm lgWidth={5}>
          <Stack direction="row" spacing={2} alignItems="center">
            <LoadingButton variant="outlined" loading={testing} onClick={onTest}>
              {t("billing.testConnection")}
            </LoadingButton>
            {testOk && <Box sx={{ color: "success.main" }}>{t("billing.testOk")}</Box>}
          </Stack>
          <NoMarginHelperText sx={{ mt: 1 }}>{t("billing.testHint")}</NoMarginHelperText>
        </SettingForm>

        {numberField("billing_renew_lead_days", t("billing.renewLead"), t("billing.renewLeadDes"))}
        {numberField("billing_grace_days", t("billing.graceDays"), t("billing.graceDaysDes"))}
        {numberField("billing_due_days", t("billing.dueDays"), t("billing.dueDaysDes"), 1)}
        {numberField("billing_min_charge_cents", t("billing.minCharge"), t("billing.minChargeDes"), 0)}
      </SettingSectionContent>
    </SettingSection>
  );
};

export default PaymentProviders;
