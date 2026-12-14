// k6 load test. Run: k6 run tests/load-test.js
// Each virtual user signs its own JWT, so every VU has its own rate-limit bucket.
import http from "k6/http";
import { check, sleep } from "k6";
import crypto from "k6/crypto";
import encoding from "k6/encoding";

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080";
const SECRET = __ENV.JWT_SECRET || "dev-secret-change-me";

export const options = {
  stages: [
    { duration: "20s", target: 200 },
    { duration: "40s", target: 800 },
    { duration: "60s", target: 800 },
    { duration: "20s", target: 0 },
  ],
  thresholds: {
    http_req_duration: ["p(95)<200"],
    "checks{check:only 200 or 429}": ["rate==1.00"],
  },
};

function sign(sub) {
  const b64 = (obj) => encoding.b64encode(JSON.stringify(obj), "rawurl");
  const body = `${b64({ alg: "HS256", typ: "JWT" })}.${b64({ sub, exp: Math.floor(Date.now() / 1000) + 3600 })}`;
  return `${body}.${crypto.hmac("sha256", SECRET, body, "base64rawurl")}`;
}

let token;

export default function () {
  token = token || sign(`user-${__VU}`);
  const res = http.get(`${BASE_URL}/api/get`, {
    headers: { Authorization: `Bearer ${token}` },
    tags: { name: "/api/get" },
    responseCallback: http.expectedStatuses(200, 429), // 429 is the limiter working, not a failure
  });
  check(res, { "only 200 or 429": (r) => r.status === 200 || r.status === 429 }, { check: "only 200 or 429" });
  sleep(0.1);
}
