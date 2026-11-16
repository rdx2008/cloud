import {
  Box,
  Button,
  Chip,
  Container,
  MenuItem,
  Stack,
  Table,
  TableBody,
  TableContainer,
  TableHead,
  TableRow,
} from "@mui/material";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  AdminOrderDto,
  adminCancelOrder,
  adminListOrders,
  adminMarkOrderPaid,
  OrderStatus,
} from "../../../api/billing.ts";
import { useAppDispatch } from "../../../redux/hooks.ts";
import { confirmOperation } from "../../../redux/thunks/dialog.ts";
import { formatBRL } from "../../../util/money.ts";
import {
  DenseFilledTextField,
  NoWrapTableCell,
  SecondaryButton,
  StyledTableContainerPaper,
} from "../../Common/StyledComponents.tsx";
import ArrowSync from "../../Icons/ArrowSync.tsx";
import PageContainer from "../../Pages/PageContainer.tsx";
import PageHeader from "../../Pages/PageHeader.tsx";
import TablePagination from "../Common/TablePagination.tsx";

const statusColor: Record<OrderStatus, "default" | "success" | "warning" | "error" | "info"> = {
  pending: "warning",
  paid: "success",
  expired: "default",
  cancelled: "default",
  refunded: "error",
};

const formatDate = (iso?: string) => (iso ? new Date(iso).toLocaleDateString("pt-BR") : "-");

const OrderList = () => {
  const { t } = useTranslation("dashboard");
  const dispatch = useAppDispatch();
  const [loading, setLoading] = useState(true);
  const [orders, setOrders] = useState<AdminOrderDto[]>([]);
  const [count, setCount] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const [status, setStatus] = useState<OrderStatus | "">("");

  const fetchOrders = () => {
    setLoading(true);
    dispatch(adminListOrders({ page, page_size: pageSize, status }))
      .then((res) => {
        setOrders(res.orders);
        setCount(res.pagination.total_items ?? 0);
      })
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    fetchOrders();
  }, [page, pageSize, status]);

  const onMarkPaid = (order: AdminOrderDto) => () => {
    dispatch(confirmOperation(t("billing.markPaidConfirm", { id: order.id }))).then(() => {
      dispatch(adminMarkOrderPaid(order.id)).then(fetchOrders);
    });
  };

  const onCancel = (order: AdminOrderDto) => () => {
    dispatch(confirmOperation(t("billing.cancelOrderConfirm", { id: order.id }))).then(() => {
      dispatch(adminCancelOrder(order.id)).then(fetchOrders);
    });
  };

  return (
    <PageContainer>
      <Container maxWidth="xl">
        <PageHeader title={t("vas.orders")} />
        <Stack direction="row" spacing={1} sx={{ mb: 2 }} alignItems="center">
          <DenseFilledTextField
            select
            size="small"
            label={t("billing.status")}
            value={status}
            onChange={(e) => {
              setPage(1);
              setStatus(e.target.value as OrderStatus | "");
            }}
            sx={{ width: 200 }}
          >
            <MenuItem value="">{t("billing.statusAll")}</MenuItem>
            {(Object.keys(statusColor) as OrderStatus[]).map((s) => (
              <MenuItem key={s} value={s}>
                {t(`billing.status_${s}`)}
              </MenuItem>
            ))}
          </DenseFilledTextField>
          <SecondaryButton onClick={fetchOrders} disabled={loading} variant="contained" startIcon={<ArrowSync />}>
            {t("node.refresh")}
          </SecondaryButton>
        </Stack>
        <TableContainer component={StyledTableContainerPaper}>
          <Table size="small" stickyHeader sx={{ width: "100%" }}>
            <TableHead>
              <TableRow>
                <NoWrapTableCell>#</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.buyer")}</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.planName")}</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.kind")}</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.months")}</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.amount")}</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.status")}</NoWrapTableCell>
                <NoWrapTableCell>{t("billing.dueDate")}</NoWrapTableCell>
                <NoWrapTableCell align="right" />
              </TableRow>
            </TableHead>
            <TableBody>
              {orders.map((o) => (
                <TableRow key={o.id} hover>
                  <NoWrapTableCell>{o.id}</NoWrapTableCell>
                  <NoWrapTableCell>
                    {o.user_nick}
                    <Box component="span" sx={{ color: "text.secondary", ml: 1 }}>
                      {o.user_email}
                    </Box>
                  </NoWrapTableCell>
                  <NoWrapTableCell>{o.plan_name}</NoWrapTableCell>
                  <NoWrapTableCell>{t(`billing.kind_${o.kind}`)}</NoWrapTableCell>
                  <NoWrapTableCell>{o.months}</NoWrapTableCell>
                  <NoWrapTableCell>
                    {formatBRL(o.amount_cents)}
                    {o.credit_cents > 0 && (
                      <Box component="span" sx={{ color: "text.secondary", ml: 1 }}>
                        (-{formatBRL(o.credit_cents)})
                      </Box>
                    )}
                  </NoWrapTableCell>
                  <NoWrapTableCell>
                    <Chip size="small" color={statusColor[o.status]} label={t(`billing.status_${o.status}`)} />
                  </NoWrapTableCell>
                  <NoWrapTableCell>{formatDate(o.due_date)}</NoWrapTableCell>
                  <NoWrapTableCell align="right">
                    {(o.status === "pending" || o.status === "expired" || o.status === "cancelled") && (
                      <Button size="small" onClick={onMarkPaid(o)}>
                        {t("billing.markPaid")}
                      </Button>
                    )}
                    {o.status === "pending" && (
                      <Button size="small" color="error" onClick={onCancel(o)}>
                        {t("billing.cancelOrder")}
                      </Button>
                    )}
                  </NoWrapTableCell>
                </TableRow>
              ))}
              {!loading && orders.length === 0 && (
                <TableRow>
                  <NoWrapTableCell colSpan={9} align="center">
                    {t("billing.noOrders")}
                  </NoWrapTableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>
        {count > 0 && (
          <Box sx={{ mt: 1 }}>
            <TablePagination
              page={page}
              totalItems={count}
              rowsPerPage={pageSize}
              rowsPerPageOptions={[10, 25, 50, 100]}
              onRowsPerPageChange={(value) => {
                setPage(1);
                setPageSize(value);
              }}
              onChange={(_, value) => setPage(value)}
            />
          </Box>
        )}
      </Container>
    </PageContainer>
  );
};

export default OrderList;
