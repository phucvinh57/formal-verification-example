export type Status =
  | "pending"
  | "paid"
  | "shipped"
  | "delivered"
  | "cancelled"
  | "expired"
  | "refunded";

export interface User {
  id: number;
  name: string;
  role: "customer" | "admin";
  walletCents: number;
}

export interface Product {
  id: number;
  name: string;
  description: string;
  category: string;
  emoji: string;
  priceCents: number;
  stock: number;
  reserved: number;
  available: number;
  active: boolean;
}

export interface CartItem {
  productId: number;
  name: string;
  emoji: string;
  priceCents: number;
  quantity: number;
  available: number;
}

export interface Cart {
  items: CartItem[];
  subtotalCents: number;
}

export interface Quote {
  code: string;
  subtotalCents: number;
  discountCents: number;
  totalCents: number;
}

export interface OrderItem {
  productId: number;
  name: string;
  emoji: string;
  priceCents: number;
  quantity: number;
}

export interface Order {
  id: number;
  userId: number;
  userName: string;
  status: Status;
  subtotalCents: number;
  discountCents: number;
  totalCents: number;
  refundedCents: number;
  couponCode?: string;
  paymentMethod?: "wallet" | "card";
  /** Of the latest payment. */
  paymentStatus?: "processing" | "succeeded" | "failed" | "reversing" | "reversed";
  createdAt: string;
  expiresAt: string;
  items?: OrderItem[];
}

export interface StockMovement {
  id: number;
  productId: number;
  delta: number;
  note: string;
  createdAt: string;
}

export interface Dashboard {
  orders: number;
  revenueCents: number;
  byStatus: { status: Status; orders: number; totalCents: number }[];
  topProducts: { productId: number; name: string; emoji: string; units: number }[];
  lowStock: Product[];
}

export interface Provider {
  settings: { delayMs: number; failureRate: number };
  charges: {
    id: string;
    orderId: number;
    amountCents: number;
    refundedCents: number;
    createdAt: string;
  }[];
}
