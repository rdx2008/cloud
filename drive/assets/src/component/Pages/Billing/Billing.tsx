import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Grid2,
  LinearProgress,
  Stack,
  Table,
  TableBody,
  TableContainer,
  TableHead,
  TableRow,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from "@mui/material";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { getUserCapacity } from "../../../api/api.ts";
import { getBillingMe, getBillingOrders, getBillingPlans, MeDto, OrderDto, OrderStatus, PeriodDto, PlanDto } from "../../../api/billing.ts";
import { Capacity } from "../../../api/user.ts";
import { useAppDispatch } from "../../../redux/hooks.ts";
import { sizeToString } from "../../../util/index.ts";
import { formatBRL } from "../../../util/money.ts";
import { NoWrapCell, StyledTableContainerPaper } from "../../Common/StyledComponents.tsx";
import PageContainer from "../PageContainer.tsx";
import PageHeader from "../PageHeader.tsx";
import CheckoutDialog from "./CheckoutDialog.tsx";

const statusColor: Record<OrderStatus, "default" | "success" | "warning" | "error"> = {
  pending: "warning",
  paid: "success",
  expired: "default",
  cancelled: "default",
  refunded: "error",
};

const formatDate = (iso?: string) => (iso ? new Date(iso).toLocaleDateString() : "-");

const Billing = () => {
  const { t } = useTranslation("application");
  const dispatch = useAppDispatch();
  const [plans, setPlans] = useState<PlanDto[]>([]);
  const [me, setMe] = useState<MeDto | null>(null);
  const [orders, setOrders] = useState<OrderDto[]>([]);
  const [capacity, setCapacity] = useState<Capacity | null>(null);
  const [periodByPlan, setPeriodByPlan] = useState<Record<number, number>>({});
  const [checkout, setCheckout] = useState<{ plan: PlanDto; period: PeriodDto } | null>(null);
  const [notice, setNotice] = useState("");

  const refresh = () => {
    dispatch(getBillingPlans()).then(setPlans);
    dispatch(getBillingMe()).then(setMe);
    dispatch(getBillingOrders()).then(setOrders);
    dispatch(getUserCapacity()).then(setCapacity);
  };

  useEffect(refresh, []);

  const selectedPeriod = (plan: PlanDto): PeriodDto | undefined => {
    const wanted = periodByPlan[plan.id as number];
    return plan.periods.find((p) => p.id === wanted) ?? plan.periods[0];
  };

  const now = Date.now();
  const inGrace = !!me?.expires_at && new Date(me.expires_at).getTime() < now;

  const planButtonLabel = (plan: PlanDto) => {
    if (me?.plan?.id === plan.id) {
      return t("billing.renew");
    }
    return me?.plan ? t("billing.change") : t("billing.subscribe");
  };

  return (
    <PageContainer>
      <Container maxWidth="lg">
        <PageHeader title={t("billing.title")} />
        <Stack spacing={3}>
          {notice && (
            <Alert severity="success" onClose={() => setNotice("")}>
              {notice}
            </Alert>
          )}
          {me?.pending_order?.payment_url && (
            <Alert
              severity="warning"
              action={
                <Button color="inherit" size="small" href={me.pending_order.payment_url} target="_blank" rel="noopener">
                  {t("billing.payNow")}
                </Button>
              }
            >
              {t("billing.pendingTitle")} {formatBRL(me.pending_order.amount_cents)} ·{" "}
              {t("billing.dueOn", { date: formatDate(me.pending_order.due_date) })}
            </Alert>
          )}

          <Card variant="outlined">
            <CardContent>
              <Typography variant="overline" color="text.secondary">
                {t("billing.currentPlan")}
              </Typography>
              <Typography variant="h5" fontWeight={600}>
                {me?.plan?.name ?? t("billing.freePlan")}
              </Typography>
              <Typography color="text.secondary">
                {me?.plan && me.expires_at
                  ? t("billing.expiresOn", { date: formatDate(me.expires_at) })
                  : t("billing.noPlan")}
              </Typography>
              {inGrace && me?.grace_ends_at && (
                <Alert severity="warning" sx={{ mt: 1 }}>
                  {t("billing.graceUntil", { date: formatDate(me.grace_ends_at) })}
                </Alert>
              )}
              {capacity && capacity.total > 0 && (
                <Box sx={{ mt: 2 }}>
                  <LinearProgress
                    variant="determinate"
                    value={Math.min(100, (capacity.used / capacity.total) * 100)}
                  />
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                    {sizeToString(capacity.used)} / {sizeToString(capacity.total)}
                  </Typography>
                </Box>
              )}
            </CardContent>
          </Card>

          <Typography variant="h6">{t("billing.choosePlan")}</Typography>
          <Grid2 container spacing={2}>
            <Grid2 size={{ xs: 12, sm: 6, md: 4 }}>
              <Card variant="outlined" sx={{ height: "100%" }}>
                <CardContent>
                  <Typography variant="h6" fontWeight={600}>
                    {t("billing.freePlan")}
                  </Typography>
                  <Typography color="text.secondary" sx={{ mb: 2 }}>
                    {t("billing.freePlanDes")}
                  </Typography>
                  {!me?.plan && <Chip size="small" color="primary" label={t("billing.current")} />}
                </CardContent>
              </Card>
            </Grid2>
            {plans.map((plan) => {
              const period = selectedPeriod(plan);
              return (
                <Grid2 key={plan.id} size={{ xs: 12, sm: 6, md: 4 }}>
                  <Card variant="outlined" sx={{ height: "100%" }}>
                    <CardContent>
                      <Typography variant="h6" fontWeight={600}>
                        {plan.name}
                      </Typography>
                      <Typography color="text.secondary" sx={{ mb: 2, whiteSpace: "pre-line" }}>
                        {plan.description}
                      </Typography>
                      {period && (
                        <>
                          <ToggleButtonGroup
                            exclusive
                            size="small"
                            value={period.id}
                            onChange={(_e, value) => {
                              if (value !== null) {
                                setPeriodByPlan((prev) => ({ ...prev, [plan.id as number]: value }));
                              }
                            }}
                            sx={{ mb: 2, flexWrap: "wrap" }}
                          >
                            {plan.periods.map((p) => (
                              <ToggleButton key={p.id} value={p.id as number}>
                                {t("billing.monthsLabel", { count: p.months })}
                              </ToggleButton>
                            ))}
                          </ToggleButtonGroup>
                          <Typography variant="h5" fontWeight={600} sx={{ mb: 2 }}>
                            {formatBRL(period.price_cents)}
                          </Typography>
                          <Stack direction="row" spacing={1} alignItems="center">
                            <Button variant="contained" onClick={() => setCheckout({ plan, period })}>
                              {planButtonLabel(plan)}
                            </Button>
                            {me?.plan?.id === plan.id && <Chip size="small" color="primary" label={t("billing.current")} />}
                          </Stack>
                        </>
                      )}
                    </CardContent>
                  </Card>
                </Grid2>
              );
            })}
          </Grid2>

          <Typography variant="h6">{t("billing.invoices")}</Typography>
          <TableContainer component={StyledTableContainerPaper}>
            <Table size="small" sx={{ width: "100%" }}>
              <TableHead>
                <TableRow>
                  <NoWrapCell>{t("billing.colDate")}</NoWrapCell>
                  <NoWrapCell>{t("billing.colInvoice")}</NoWrapCell>
                  <NoWrapCell>{t("billing.colStatus")}</NoWrapCell>
                  <NoWrapCell align="right" />
                </TableRow>
              </TableHead>
              <TableBody>
                {orders.map((o) => (
                  <TableRow key={o.id}>
                    <NoWrapCell>{formatDate(o.created_at)}</NoWrapCell>
                    <NoWrapCell>
                      {t(`billing.kind_${o.kind}`)} · {t("billing.monthsLabel", { count: o.months })} ·{" "}
                      {formatBRL(o.amount_cents)}
                    </NoWrapCell>
                    <NoWrapCell>
                      <Chip size="small" color={statusColor[o.status]} label={t(`billing.status_${o.status}`)} />
                    </NoWrapCell>
                    <NoWrapCell align="right">
                      {o.status === "pending" && o.payment_url && (
                        <Button size="small" href={o.payment_url} target="_blank" rel="noopener">
                          {t("billing.payNow")}
                        </Button>
                      )}
                    </NoWrapCell>
                  </TableRow>
                ))}
                {orders.length === 0 && (
                  <TableRow>
                    <NoWrapCell colSpan={4} align="center">
                      {t("billing.noInvoices")}
                    </NoWrapCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </TableContainer>
        </Stack>
      </Container>

      <CheckoutDialog
        open={!!checkout}
        plan={checkout?.plan ?? null}
        period={checkout?.period ?? null}
        me={me}
        onClose={() => setCheckout(null)}
        onDone={(message) => {
          if (message) {
            setNotice(message);
          }
          refresh();
        }}
      />
    </PageContainer>
  );
};

export default Billing;
