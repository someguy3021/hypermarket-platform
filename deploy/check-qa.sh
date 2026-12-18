#!/usr/bin/env bash
# Live Q&A verification (S5): buyer asks -> seller answers -> both visible.
set -e
GW=http://localhost:8090
BUYER=$(curl -s -X POST $GW/api/v1/auth/login -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"password123"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
SELLER=$(curl -s -X POST $GW/api/v1/auth/login -H "Content-Type: application/json" \
  -d '{"username":"seller","password":"password123"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')

echo "--- buyer asks about HM-CPU-001 ---"
curl -s -X POST "$GW/api/v1/products/HM-CPU-001/questions" \
  -H "Authorization: Bearer $BUYER" -H "Content-Type: application/json" \
  -d '{"text":"Подойдёт ли кулер из комплекта для разгона?"}' | head -c 300
echo
QID=$(curl -s "$GW/api/v1/products/HM-CPU-001/questions" \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["questions"][0]["id"])')
echo "--- seller answers ---"
curl -s -X POST "$GW/api/v1/seller/questions/$QID/answer" \
  -H "Authorization: Bearer $SELLER" -H "Content-Type: application/json" \
  -d '{"answer_text":"Штатного кулера хватит для стока; под разгон берите башню от 120 мм."}' | head -c 300
echo
echo "--- public card Q&A now shows ---"
curl -s "$GW/api/v1/products/HM-CPU-001/questions" | python3 -c 'import sys,json;q=json.load(sys.stdin)["questions"][0];print(q["text"], "->", q.get("answer_text"))'
echo "--- seller cabinet Q&A feed ---"
curl -s "$GW/api/v1/seller/questions?limit=5" -H "Authorization: Bearer $SELLER" | python3 -c 'import sys,json;d=json.load(sys.stdin);print("questions:", len(d["questions"]))'
