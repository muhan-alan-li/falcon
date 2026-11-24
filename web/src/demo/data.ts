import type {
  Account,
  Budget,
  Label,
  LabelKind,
  Transaction,
  User,
} from "../api/types";

export interface DemoState {
  version: number;
  users: User[];
  accounts: Account[];
  labels: Label[];
  budgets: Budget[];
  transactions: Transaction[];
  nextTransactionId: number;
  nextLabelId: number;
  nextAccountId: number;
}

export const DEMO_STATE_VERSION = 2;

interface TransactionSpec {
  account: number;
  label: number | null;
  payee: string;
  memo: string;
  amount: number;
  day: number;
  excluded?: boolean;
  pending?: boolean;
  needsReview?: boolean;
  source?: Transaction["source"];
  externalId?: string;
  original?: {
    amount: number;
    currency: string;
    rate: string;
    reason: string;
  };
}

const ALEX_SPECS: TransactionSpec[] = [
  {
    account: 1,
    label: 13,
    payee: "Northwind Studio",
    memo: "Salary deposit",
    amount: 325000,
    day: 1,
  },
  {
    account: 1,
    label: 13,
    payee: "Northwind Studio",
    memo: "Salary deposit",
    amount: 325000,
    day: 16,
  },
  {
    account: 2,
    label: 4,
    payee: "Mapleview Properties",
    memo: "Monthly rent",
    amount: -185000,
    day: 2,
  },
  {
    account: 2,
    label: 1,
    payee: "Loblaws",
    memo: "Weekly groceries",
    amount: -6840,
    day: 3,
  },
  {
    account: 1,
    label: 1,
    payee: "Metro",
    memo: "Groceries",
    amount: -9235,
    day: 8,
  },
  {
    account: 2,
    label: 1,
    payee: "No Frills",
    memo: "Groceries",
    amount: -5412,
    day: 13,
  },
  {
    account: 1,
    label: 1,
    payee: "Sobeys",
    memo: "Groceries",
    amount: -11208,
    day: 19,
  },
  {
    account: 2,
    label: 1,
    payee: "Loblaws",
    memo: "Weekly groceries",
    amount: -7890,
    day: 25,
  },
  {
    account: 2,
    label: 2,
    payee: "Tim Hortons",
    memo: "Coffee",
    amount: -235,
    day: 4,
  },
  {
    account: 2,
    label: 2,
    payee: "The Keg",
    memo: "Dinner",
    amount: -6240,
    day: 9,
  },
  {
    account: 2,
    label: 2,
    payee: "Uber Eats",
    memo: "Lunch",
    amount: -3120,
    day: 14,
  },
  {
    account: 2,
    label: 2,
    payee: "Starbucks",
    memo: "Coffee",
    amount: -680,
    day: 20,
  },
  {
    account: 2,
    label: 2,
    payee: "Pizza Pizza",
    memo: "Dinner",
    amount: -2890,
    day: 26,
  },
  {
    account: 1,
    label: 3,
    payee: "TTC",
    memo: "Transit pass",
    amount: -15600,
    day: 5,
  },
  { account: 2, label: 3, payee: "Uber", memo: "Ride", amount: -1850, day: 11 },
  {
    account: 2,
    label: 3,
    payee: "TTC",
    memo: "Transit",
    amount: -325,
    day: 17,
  },
  {
    account: 2,
    label: 3,
    payee: "Shell",
    memo: "Fuel",
    amount: -6400,
    day: 23,
  },
  {
    account: 1,
    label: 5,
    payee: "Hydro One",
    memo: "Electricity",
    amount: -9840,
    day: 6,
  },
  {
    account: 1,
    label: 5,
    payee: "Bell Canada",
    memo: "Internet",
    amount: -12650,
    day: 21,
  },
  {
    account: 2,
    label: 6,
    payee: "Amazon.ca",
    memo: "Online order",
    amount: -4599,
    day: 7,
  },
  {
    account: 2,
    label: 6,
    payee: "IKEA",
    memo: "Home items",
    amount: -12800,
    day: 18,
  },
  {
    account: 2,
    label: 6,
    payee: "Uniqlo",
    memo: "Clothing",
    amount: -3299,
    day: 27,
  },
  {
    account: 1,
    label: 7,
    payee: "Shoppers Drug Mart",
    memo: "Pharmacy",
    amount: -4500,
    day: 10,
  },
  {
    account: 1,
    label: 7,
    payee: "Dental Clinic",
    memo: "Checkup",
    amount: -8750,
    day: 24,
  },
  {
    account: 2,
    label: 8,
    payee: "Netflix",
    memo: "Subscription",
    amount: -1899,
    day: 12,
  },
  {
    account: 2,
    label: 8,
    payee: "Cineplex",
    memo: "Movie",
    amount: -2400,
    day: 22,
  },
  {
    account: 2,
    label: 8,
    payee: "Spotify",
    memo: "Subscription",
    amount: -1199,
    day: 28,
  },
  {
    account: 1,
    label: null,
    payee: "Corner Store",
    memo: "Miscellaneous",
    amount: -1250,
    day: 14,
  },
  {
    account: 2,
    label: null,
    payee: "Freshco",
    memo: "Groceries",
    amount: -3420,
    day: 28,
    pending: true,
  },
  {
    account: 2,
    label: 2,
    payee: "Tim Hortons",
    memo: "Coffee",
    amount: -1890,
    day: 29,
    pending: true,
  },
  {
    account: 2,
    label: null,
    payee: "Maple Market",
    memo: "Card purchase",
    amount: -8900,
    day: 26,
    needsReview: true,
    original: {
      amount: -6500,
      currency: "USD",
      rate: "1.3692",
      reason: "Foreign currency amount. Check the converted total.",
    },
  },
  {
    account: 1,
    label: null,
    payee: "Internal Transfer",
    memo: "Transfer to savings",
    amount: -50000,
    day: 30,
    excluded: true,
  },
  {
    account: 3,
    label: 14,
    payee: "Northwind Credit Union",
    memo: "Monthly interest",
    amount: 1280,
    day: 28,
  },
  {
    account: 2,
    label: 15,
    payee: "Amazon.ca",
    memo: "Return refund",
    amount: 4599,
    day: 22,
  },
];

const SAM_SPECS: TransactionSpec[] = [
  {
    account: 4,
    label: 16,
    payee: "Riverbend Co.",
    memo: "Salary deposit",
    amount: 285000,
    day: 1,
  },
  {
    account: 5,
    label: 11,
    payee: "Oakwood Rentals",
    memo: "Monthly rent",
    amount: -150000,
    day: 2,
  },
  {
    account: 5,
    label: 9,
    payee: "Sobeys",
    memo: "Groceries",
    amount: -8240,
    day: 5,
  },
  {
    account: 5,
    label: 9,
    payee: "Metro",
    memo: "Groceries",
    amount: -6120,
    day: 15,
  },
  {
    account: 5,
    label: 10,
    payee: "Tim Hortons",
    memo: "Coffee",
    amount: -420,
    day: 6,
  },
  {
    account: 5,
    label: 10,
    payee: "Harvey's",
    memo: "Lunch",
    amount: -1380,
    day: 12,
  },
  {
    account: 4,
    label: 12,
    payee: "TTC",
    memo: "Transit pass",
    amount: -15600,
    day: 3,
  },
  {
    account: 5,
    label: 12,
    payee: "Uber",
    memo: "Ride",
    amount: -2250,
    day: 18,
  },
  {
    account: 4,
    label: null,
    payee: "Utilities Co.",
    memo: "Electricity",
    amount: -7320,
    day: 9,
  },
  {
    account: 5,
    label: null,
    payee: "Book Store",
    memo: "Books",
    amount: -3490,
    day: 21,
  },
  {
    account: 4,
    label: null,
    payee: "Internal Transfer",
    memo: "Transfer",
    amount: -25000,
    day: 27,
    excluded: true,
  },
];

function isoDay(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

function monthKey(now: Date, offset: number): string {
  const date = new Date(now.getFullYear(), now.getMonth() - offset, 1);
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`;
}

function postedDate(now: Date, offset: number, day: number): string {
  const month = monthKey(now, offset);
  const year = Number(month.slice(0, 4));
  const number = Number(month.slice(5, 7));
  const lastDay = new Date(year, number, 0).getDate();
  const chosen = Math.min(day, lastDay);
  return `${month}-${String(chosen).padStart(2, "0")}`;
}

function includeDay(now: Date, offset: number, day: number): boolean {
  return offset !== 0 || day <= now.getDate();
}

function variedAmount(amount: number, index: number, offset: number): number {
  if (amount > 0) {
    return amount;
  }
  const factors = [1.06, 0.97, 1, 0.92];
  const factor = factors[offset % factors.length] ?? 1;
  const jitter = 1 + ((index % 5) - 2) * 0.02;
  return Math.round(amount * factor * jitter);
}

function buildTransaction(
  now: Date,
  spec: TransactionSpec,
  offset: number,
  index: number,
  id: number,
  labelName: string | null,
): Transaction {
  const postedOn = postedDate(now, offset, spec.day);
  const month = postedOn.slice(0, 7);
  const needsReview = spec.needsReview ?? false;
  return {
    id,
    account_id: spec.account,
    account_name: "",
    external_id: spec.externalId ?? `DEMO-${String(id).padStart(5, "0")}`,
    posted_on: postedOn,
    transacted_on: postedOn,
    amount_minor: variedAmount(spec.amount, index, offset),
    currency: "CAD",
    payee: spec.payee,
    memo: spec.memo,
    label_id: spec.label,
    label_name: labelName,
    excluded: spec.excluded ?? false,
    deleted_at: null,
    source: spec.source ?? "csv",
    pending: spec.pending ?? false,
    reviewed: needsReview ? false : true,
    needs_review: needsReview,
    review_reason: spec.original?.reason ?? "",
    original_amount_minor: spec.original?.amount ?? null,
    original_currency: spec.original?.currency ?? "CAD",
    fx_rate: spec.original?.rate ?? "1",
    deleted_by: "",
    source_import_id: null,
    source_file_name:
      spec.source === "manual" ? null : `${month}-statement.csv`,
    created_at: `${postedOn}T10:00:00Z`,
    updated_at: `${postedOn}T10:00:00Z`,
  };
}

export function createDemoState(now: Date): DemoState {
  const stamp = `${isoDay(now)}T09:00:00Z`;

  const users: User[] = [
    { id: 1, name: "Alex", email: "alex@example.com" },
    { id: 2, name: "Sam", email: "sam@example.com" },
  ];

  const accounts: Account[] = [
    {
      id: 1,
      user_id: 1,
      name: "Everyday Chequing",
      type: "chequing",
      currency: "CAD",
      format: "",
      plaid_linked: false,
      created_at: stamp,
    },
    {
      id: 2,
      user_id: 1,
      name: "Visa Card",
      type: "credit_card",
      currency: "CAD",
      format: "amex_ca",
      plaid_linked: false,
      created_at: stamp,
    },
    {
      id: 3,
      user_id: 1,
      name: "Savings",
      type: "savings",
      currency: "CAD",
      format: "",
      plaid_linked: false,
      created_at: stamp,
    },
    {
      id: 4,
      user_id: 2,
      name: "Joint Chequing",
      type: "chequing",
      currency: "CAD",
      format: "",
      plaid_linked: false,
      created_at: stamp,
    },
    {
      id: 5,
      user_id: 2,
      name: "Mastercard",
      type: "credit_card",
      currency: "CAD",
      format: "amex_ca",
      plaid_linked: false,
      created_at: stamp,
    },
  ];

  const labelNames: Array<[number, number, string, LabelKind]> = [
    [1, 1, "Groceries", "out"],
    [2, 1, "Dining", "out"],
    [3, 1, "Transport", "out"],
    [4, 1, "Housing", "out"],
    [5, 1, "Utilities", "out"],
    [6, 1, "Shopping", "out"],
    [7, 1, "Health", "out"],
    [8, 1, "Entertainment", "out"],
    [9, 2, "Groceries", "out"],
    [10, 2, "Dining", "out"],
    [11, 2, "Housing", "out"],
    [12, 2, "Transport", "out"],
    [13, 1, "Salary", "in"],
    [14, 1, "Interest", "in"],
    [15, 1, "Refunds", "in"],
    [16, 2, "Salary", "in"],
  ];
  const labels: Label[] = labelNames.map(([id, userId, name, kind]) => ({
    id,
    user_id: userId,
    name,
    kind,
    created_at: stamp,
  }));
  const nameById = new Map<number, string>(
    labelNames.map(([id, , name]) => [id, name]),
  );

  const budgetAmounts: Array<[number, number]> = [
    [1, 80000],
    [2, 40000],
    [3, 25000],
    [4, 180000],
    [5, 20000],
    [6, 30000],
    [7, 15000],
    [8, 10000],
    [9, 60000],
    [10, 30000],
    [11, 150000],
    [12, 20000],
  ];
  const budgets: Budget[] = budgetAmounts.map(([labelId, amountMinor]) => ({
    label_id: labelId,
    label_name: nameById.get(labelId) ?? "",
    amount_minor: amountMinor,
    updated_at: stamp,
  }));

  const transactions: Transaction[] = [];
  let id = 1;
  for (let offset = 3; offset >= 0; offset -= 1) {
    ALEX_SPECS.forEach((spec, index) => {
      if (!includeDay(now, offset, spec.day)) {
        return;
      }
      transactions.push(
        buildTransaction(
          now,
          spec,
          offset,
          index,
          id,
          spec.label === null ? null : (nameById.get(spec.label) ?? null),
        ),
      );
      id += 1;
    });
    SAM_SPECS.forEach((spec, index) => {
      if (!includeDay(now, offset, spec.day)) {
        return;
      }
      transactions.push(
        buildTransaction(
          now,
          spec,
          offset,
          index,
          id,
          spec.label === null ? null : (nameById.get(spec.label) ?? null),
        ),
      );
      id += 1;
    });
  }

  const alexIds = transactions
    .filter(
      (transaction) =>
        accounts.find((account) => account.id === transaction.account_id)
          ?.user_id === 1,
    )
    .slice(-10);
  const samIds = transactions
    .filter(
      (transaction) =>
        accounts.find((account) => account.id === transaction.account_id)
          ?.user_id === 2,
    )
    .slice(-5);
  const queued = new Set<number>(
    [...alexIds, ...samIds].map((transaction) => transaction.id),
  );
  for (const transaction of transactions) {
    if (queued.has(transaction.id)) {
      transaction.reviewed = false;
    }
  }

  return {
    version: DEMO_STATE_VERSION,
    users,
    accounts,
    labels,
    budgets,
    transactions,
    nextTransactionId: id,
    nextLabelId: 17,
    nextAccountId: 6,
  };
}
