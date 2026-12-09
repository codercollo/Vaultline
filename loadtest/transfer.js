import http from "k6/http";
import { check, sleep } from "k6";
import { Counter, Trend } from "k6/metrics";

const transferLatency = new Trend("vaultline_transfer_duration_ms", true);
const transferRejected = new Counter("vaultline_transfer_rejected_total");

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080";
const AUTH_TOKEN = __ENV.AUTH_TOKEN || "";
const SENDER_WALLET_ID = Number(__ENV.SENDER_WALLET_ID || 1);
const RECEIVER_WALLET_ID = Number(__ENV.RECEIVER_WALLET_ID || 2);

export const options = {
  scenarios: {
    warmup_and_steady: {
      executor: "ramping-vus",
      startVUs: 1,
      stages: [
        { duration: "15s", target: 10 }, // warmup
        { duration: "45s", target: 50 }, // sustained load
        { duration: "15s", target: 100 }, // peak burst
        { duration: "10s", target: 0 }, // ramp down
      ],
      gracefulRampDown: "10s",
    },
  },
  thresholds: {
    http_req_failed: ["rate<0.01"],
    vaultline_transfer_duration_ms: ["p(95)<250", "p(99)<500"],
  },
};

function genUUIDv4() {
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === "x" ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

export default function () {
  const payload = JSON.stringify({
    transaction_id: genUUIDv4(),
    from_wallet_id: SENDER_WALLET_ID,
    to_wallet_id: RECEIVER_WALLET_ID,
    amount: "1.00",
    currency: "USD",
  });

  const params = {
    headers: {
      "Content-Type": "application/json",
      ...(AUTH_TOKEN ? { Authorization: `Bearer ${AUTH_TOKEN}` } : {}),
    },
  };

  const res = http.post(
    `${BASE_URL}/v1/wallet/balance_transfer`,
    payload,
    params,
  );
  transferLatency.add(res.timings.duration);

  const ok = check(res, {
    "status is 200 or 400/409/422 domain reject": (r) =>
      r.status === 200 ||
      r.status === 400 ||
      r.status === 409 ||
      r.status === 422,
  });

  if (!ok || res.status !== 200) {
    transferRejected.add(1);
  }

  sleep(0.05);
}
