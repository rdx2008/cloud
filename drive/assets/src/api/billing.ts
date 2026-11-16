import { defaultOpts, send, ThunkResponse } from "./request.ts";

export interface PeriodDto {
  id?: number;
  months: number;
  price_cents: number;
  is_active: boolean;
}

export interface PlanDto {
  id?: number;
  name: string;
  description: string;
  group_id: number;
  is_active: boolean;
  sort_order: number;
  periods: PeriodDto[];
}

export type OrderStatus = "pending" | "paid" | "expired" | "cancelled" | "refunded";
export type OrderKind = "new" | "renewal" | "change";

export interface OrderDto {
  id: number;
  plan_id: number;
  period_id: number;
  kind: OrderKind;
  months: number;
  amount_cents: number;
  credit_cents: number;
  status: OrderStatus;
  payment_url?: string;
  due_date: string;
  paid_at?: string;
  period_start?: string;
  period_end?: string;
  created_at: string;
}

export interface AdminOrderDto extends OrderDto {
  user_email: string;
  user_nick: string;
  plan_name: string;
}

export interface AdminOrderList {
  orders: AdminOrderDto[];
  pagination: { page: number; page_size: number; total_items?: number };
}

export interface ListOrdersRequest {
  page: number;
  page_size: number;
  status?: OrderStatus | "";
  user_id?: number;
}

export interface QuoteDto {
  price_cents: number;
  credit_cents: number;
  charge_cents: number;
  free: boolean;
  kind: OrderKind;
  forfeited_cents: number;
}

export interface CheckoutRequest {
  plan_id: number;
  period_id: number;
  name?: string;
  tax_id?: string;
  phone?: string;
}

export interface CheckoutDto {
  order_id: number;
  payment_url?: string;
  charge_cents: number;
  free: boolean;
}

export interface MeDto {
  plan: { id: number; name: string; group_id: number } | null;
  expires_at?: string;
  grace_ends_at?: string;
  group_name: string;
  tax_id?: string;
  phone?: string;
  pending_order?: OrderDto;
}

function post<T>(url: string, data?: unknown): ThunkResponse<T> {
  return async (dispatch) => await dispatch(send(url, { method: "POST", data }, { ...defaultOpts }));
}

function get<T>(url: string): ThunkResponse<T> {
  return async (dispatch) => await dispatch(send(url, { method: "GET" }, { ...defaultOpts }));
}

export const adminListPlans = (): ThunkResponse<PlanDto[]> => post("/admin/billing/plan/list");
export const adminUpsertPlan = (plan: PlanDto): ThunkResponse<PlanDto> => post("/admin/billing/plan", { plan });
export const adminDeletePlan = (id: number): ThunkResponse<void> => {
  return async (dispatch) =>
    await dispatch(send(`/admin/billing/plan/${id}`, { method: "DELETE" }, { ...defaultOpts }));
};
export const adminListOrders = (req: ListOrdersRequest): ThunkResponse<AdminOrderList> =>
  post("/admin/billing/order/list", req);
export const adminMarkOrderPaid = (id: number): ThunkResponse<void> => post(`/admin/billing/order/${id}/mark-paid`);
export const adminCancelOrder = (id: number): ThunkResponse<void> => post(`/admin/billing/order/${id}/cancel`);
export const adminTestPayment = (): ThunkResponse<void> => post("/admin/billing/test");

export const getBillingPlans = (): ThunkResponse<PlanDto[]> => get("/billing/plans");
export const getBillingMe = (): ThunkResponse<MeDto> => get("/billing/me");
export const getBillingOrders = (): ThunkResponse<OrderDto[]> => get("/billing/orders");
export const quoteBilling = (planId: number, periodId: number): ThunkResponse<QuoteDto> =>
  post("/billing/quote", { plan_id: planId, period_id: periodId });
export const checkoutBilling = (req: CheckoutRequest): ThunkResponse<CheckoutDto> => post("/billing/checkout", req);
