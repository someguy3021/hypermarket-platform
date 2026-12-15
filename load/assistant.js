import http from "k6/http";
import { check, sleep } from "k6";

// Assistant chat scenario: T0 turns (search answers, no LLM) through the
// gateway's SSE endpoint. Run:
//   make load SCENARIO=assistant.js
// The turn ceiling is the gateway's GATEWAY_ASSISTANT_TURN_TIMEOUT; a busy
// stack shows up as increased turn latency before errors do.
export const options = {
  vus: 5,
  duration: "30s",
};

export default function () {
  const session = `k6-${__VU}-${__ITER}`;
  const payload = JSON.stringify({
    session_id: session,
    message: "какие есть в продаже коврики для ванны",
    tier: "fast",
  });
  const res = http.post(`${__ENV.BASE_URL}/api/v1/assistant/chat`, payload, {
    headers: { "Content-Type": "application/json" },
    timeout: "30s",
  });
  check(res, {
    "status 200": (r) => r.status === 200,
    "tier notice": (r) => r.body.includes("event: tier"),
    "product cards": (r) => r.body.includes("event: cards"),
    "turn completed": (r) => r.body.includes("event: done"),
  });
  sleep(1);
}
