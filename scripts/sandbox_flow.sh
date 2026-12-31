#!/usr/bin/env bash
# Sandbox flow for Subora with a Vibed test key (vbd_test_).
#
# Start the API first with APP_ENV=development (or test/staging),
# VIBED_API_KEY=vbd_test_... and VIBED_WEBHOOK_SECRET set. The API must not be
# running with APP_ENV=production: the /dev routes do not exist there.
#
# What this script does:
#   1. registers and logs in a fresh user
#   2. creates an online card order and pays it with POST /dev/cards/orders/{id}/pay
#      (which calls POST /sandbox/payments/{id}/pay on Vibed)
#   3. unfreezes nothing: it freezes the card with POST /cards/{id}/freeze
#   4. sends an approved purchase through POST /dev/cards/{id}/transactions
#      (which calls POST /sandbox/cards/{id}/transactions on Vibed)
#   5. reports whether the frozen card declined the purchase
#
# Usage:
#   BASE_URL=http://localhost:8080 ./scripts/sandbox_flow.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
EMAIL="${SANDBOX_EMAIL:-sandbox-$(date +%s)-$$@example.com}"
PASSWORD="${SANDBOX_PASSWORD:-Password123\$}"
AMOUNT_MINOR="${AMOUNT_MINOR:-1000}"
TX_AMOUNT_MINOR="${TX_AMOUNT_MINOR:-500}"

json_get() {
	python3 - "$1" "$2" <<'PY'
import json, sys
raw, path = sys.argv[1], sys.argv[2]
try:
    cur = json.loads(raw)
except Exception:
    print("")
    sys.exit(0)
for key in path.split("."):
    if isinstance(cur, dict):
        cur = cur.get(key, "")
    else:
        cur = ""
    if cur is None:
        cur = ""
print(cur if not isinstance(cur, bool) else str(cur).lower())
PY
}

request() {
	local method="$1"
	local path="$2"
	local data="${3:-}"
	local token="${4:-}"
	local args=(-sS -X "$method" "$BASE_URL$path" -H "Content-Type: application/json")
	if [[ -n "$token" ]]; then
		args+=(-H "Authorization: Bearer $token")
	fi
	if [[ -n "$data" ]]; then
		args+=(-d "$data")
	fi
	curl "${args[@]}"
}

fail_if_unsuccessful() {
	local label="$1"
	local body="$2"
	local ok
	ok="$(json_get "$body" "success")"
	if [[ "$ok" != "true" ]]; then
		echo "$label failed: $body" >&2
		exit 1
	fi
}

echo "1) Register and log in $EMAIL"
body="$(request POST /api/v1/auth/register "{\"name\":\"Sandbox User\",\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")"
fail_if_unsuccessful "register" "$body"

body="$(request POST /api/v1/auth/login "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}")"
fail_if_unsuccessful "login" "$body"
TOKEN="$(json_get "$body" "data.access_token")"
if [[ -z "$TOKEN" ]]; then
	echo "login returned no access token: $body" >&2
	exit 1
fi

echo "2) Read online card pricing"
pricing="$(request GET /api/v1/cards/pricing "" "$TOKEN")"
fail_if_unsuccessful "pricing" "$pricing"
echo "   online_card: $(json_get "$pricing" "data.online_card")"

echo "3) Create a card order for ${AMOUNT_MINOR} cents"
order="$(request POST /api/v1/cards/orders "{\"amount_minor\":$AMOUNT_MINOR}" "$TOKEN")"
fail_if_unsuccessful "create order" "$order"
ORDER_ID="$(json_get "$order" "data.id")"
echo "   order: $ORDER_ID status=$(json_get "$order" "data.status") checkout_url=$(json_get "$order" "data.checkout_url")"
echo "   pay_address=$(json_get "$order" "data.pay_address") pay_amount=$(json_get "$order" "data.pay_amount") expires_at=$(json_get "$order" "data.expires_at")"

echo "4) Pay the order through the sandbox simulator route"
paid="$(request POST "/api/v1/dev/cards/orders/$ORDER_ID/pay" "" "$TOKEN")"
fail_if_unsuccessful "sandbox pay" "$paid"
echo "   status=$(json_get "$paid" "data.status") card_id=$(json_get "$paid" "data.card_id")"

CARD_ID="$(json_get "$paid" "data.card_id")"
if [[ -z "$CARD_ID" ]]; then
	echo "   polling GET /cards/orders/$ORDER_ID to reconcile the payment"
	for _ in $(seq 1 30); do
		order_status="$(request GET "/api/v1/cards/orders/$ORDER_ID" "" "$TOKEN")"
		CARD_ID="$(json_get "$order_status" "data.card_id")"
		if [[ -n "$CARD_ID" ]]; then
			echo "   reconciled: status=$(json_get "$order_status" "data.status") card_id=$CARD_ID"
			break
		fi
		sleep 1
	done
fi
if [[ -z "$CARD_ID" ]]; then
	echo "order $ORDER_ID did not produce a card; last response: $order_status" >&2
	exit 1
fi

echo "5) Freeze the card"
frozen="$(request POST "/api/v1/cards/$CARD_ID/freeze" "" "$TOKEN")"
fail_if_unsuccessful "freeze card" "$frozen"
echo "   card status=$(json_get "$frozen" "data.status") last4=$(json_get "$frozen" "data.last4") balance_minor=$(json_get "$frozen" "data.balance_minor")"

echo "6) Simulate an approved purchase on the frozen card"
tx="$(request POST "/api/v1/dev/cards/$CARD_ID/transactions" "{\"amount_minor\":$TX_AMOUNT_MINOR,\"merchant\":\"SANDBOX\",\"outcome\":\"approved\"}" "$TOKEN")"
fail_if_unsuccessful "sandbox transaction" "$tx"
TX_STATUS="$(json_get "$tx" "data.status")"
DECLINE_REASON="$(json_get "$tx" "data.decline_reason")"
echo "   transaction: id=$(json_get "$tx" "data.id") status=$TX_STATUS decline_reason=${DECLINE_REASON:-<none>}"

echo
if [[ "$TX_STATUS" == "declined" || -n "$DECLINE_REASON" ]]; then
	echo "REPORT: frozen card declined = YES (status=$TX_STATUS, reason=${DECLINE_REASON:-<none>})"
else
	echo "REPORT: frozen card declined = NO (status=$TX_STATUS)"
fi
