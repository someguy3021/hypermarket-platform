# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: catalog.spec.ts >> keyset pagination shows more products without duplicates
- Location: e2e\catalog.spec.ts:57:1

# Error details

```
Error: expect(received).toBeGreaterThan(expected)

Expected: > 2
Received:   0
```

# Page snapshot

```yaml
- generic [ref=e1]:
  - banner [ref=e2]:
    - generic [ref=e3]:
      - link "Hypermarket" [ref=e4] [cursor=pointer]:
        - /url: /
      - textbox "Найти на Hypermarket" [ref=e7]
      - link "Заказы" [ref=e8] [cursor=pointer]:
        - /url: /orders
      - link "Корзина" [ref=e9] [cursor=pointer]:
        - /url: /cart
  - main [ref=e10]:
    - generic [ref=e11]:
      - generic [ref=e12]:
        - heading "Каталог" [level=1] [ref=e13]
        - paragraph [ref=e14]: Найдено товаров — есть ещё страницы
      - generic [ref=e15]:
        - complementary [ref=e16]
        - generic [ref=e17]:
          - generic [ref=e18]:
            - article [ref=e19]:
              - generic [ref=e20]:
                - img "Пылесос DustHawk Pro, беспроводной" [ref=e21]
                - generic [ref=e22]: Бытовая техника
              - generic [ref=e23]:
                - paragraph [ref=e24]: DustHawk
                - heading [level=2] [ref=e25]:
                  - link "Пылесос DustHawk Pro, беспроводной" [ref=e26] [cursor=pointer]:
                    - /url: /product/4710baa4-a257-4f8a-9150-f1e3c94ee8f4
                - paragraph [ref=e27]: 19 990 ₽
                - generic [ref=e28]:
                  - button "В корзину" [ref=e29]
                  - link "Подробнее" [ref=e30] [cursor=pointer]:
                    - /url: /product/4710baa4-a257-4f8a-9150-f1e3c94ee8f4
            - article [ref=e31]:
              - generic [ref=e32]:
                - img "Микроволновая печь WarmWave 20 л" [ref=e33]
                - generic [ref=e34]: Бытовая техника
              - generic [ref=e35]:
                - paragraph [ref=e36]: WarmWave
                - heading [level=2] [ref=e37]:
                  - link "Микроволновая печь WarmWave 20 л" [ref=e38] [cursor=pointer]:
                    - /url: /product/fd56ed9d-83ef-42a5-a6c8-ff48954df04b
                - paragraph [ref=e39]: 6 490 ₽
                - generic [ref=e40]:
                  - button "В корзину" [ref=e41]
                  - link "Подробнее" [ref=e42] [cursor=pointer]:
                    - /url: /product/fd56ed9d-83ef-42a5-a6c8-ff48954df04b
            - article [ref=e43]:
              - generic [ref=e44]:
                - img "Кофемашина CaffeOne Compact, автоматическая" [ref=e45]
                - generic [ref=e46]: Бытовая техника
              - generic [ref=e47]:
                - paragraph [ref=e48]: CaffeOne
                - heading [level=2] [ref=e49]:
                  - link "Кофемашина CaffeOne Compact, автоматическая" [ref=e50] [cursor=pointer]:
                    - /url: /product/9423451f-2a1b-4d90-a1ad-c7a5827f9589
                - paragraph [ref=e51]: 24 990 ₽
                - generic [ref=e52]:
                  - button "В корзину" [ref=e53]
                  - link "Подробнее" [ref=e54] [cursor=pointer]:
                    - /url: /product/9423451f-2a1b-4d90-a1ad-c7a5827f9589
            - article [ref=e55]:
              - generic [ref=e56]:
                - img "Набор посуды SteelChef 8 предметов" [ref=e57]
                - generic [ref=e58]: Товары для дома
              - generic [ref=e59]:
                - paragraph [ref=e60]: SteelChef
                - heading [level=2] [ref=e61]:
                  - link "Набор посуды SteelChef 8 предметов" [ref=e62] [cursor=pointer]:
                    - /url: /product/6f271191-186a-467f-abd3-df43f76b5e20
                - paragraph [ref=e63]: 7 990 ₽
                - generic [ref=e64]:
                  - button "В корзину" [ref=e65]
                  - link "Подробнее" [ref=e66] [cursor=pointer]:
                    - /url: /product/6f271191-186a-467f-abd3-df43f76b5e20
            - article [ref=e67]:
              - generic [ref=e68]:
                - img "Робот-пылесос HomeBot S9 с влажной уборкой" [ref=e69]
                - generic [ref=e70]: Товары для дома
              - generic [ref=e71]:
                - paragraph [ref=e72]: HomeBot
                - heading [level=2] [ref=e73]:
                  - link "Робот-пылесос HomeBot S9 с влажной уборкой" [ref=e74] [cursor=pointer]:
                    - /url: /product/efbb4f76-e83a-4d00-a64c-4e94432e8a19
                - paragraph [ref=e75]: 26 990 ₽
                - generic [ref=e76]:
                  - button "В корзину" [ref=e77]
                  - link "Подробнее" [ref=e78] [cursor=pointer]:
                    - /url: /product/efbb4f76-e83a-4d00-a64c-4e94432e8a19
            - article [ref=e79]:
              - generic [ref=e80]:
                - img "Увлажнитель воздуха AquaMist 5 л" [ref=e81]
                - generic [ref=e82]: Товары для дома
              - generic [ref=e83]:
                - paragraph [ref=e84]: AquaMist
                - heading [level=2] [ref=e85]:
                  - link "Увлажнитель воздуха AquaMist 5 л" [ref=e86] [cursor=pointer]:
                    - /url: /product/02409a5a-4695-43db-bf51-d84b2c8e9cd0
                - paragraph [ref=e87]: 4 490 ₽
                - generic [ref=e88]:
                  - button "В корзину" [ref=e89]
                  - link "Подробнее" [ref=e90] [cursor=pointer]:
                    - /url: /product/02409a5a-4695-43db-bf51-d84b2c8e9cd0
            - article [ref=e91]:
              - generic [ref=e92]:
                - img "Термопот TerraWarm 4 л" [ref=e93]
                - generic [ref=e94]: Товары для дома
              - generic [ref=e95]:
                - paragraph [ref=e96]: TerraWarm
                - heading [level=2] [ref=e97]:
                  - link "Термопот TerraWarm 4 л" [ref=e98] [cursor=pointer]:
                    - /url: /product/abdf23ea-b246-4db9-a7e6-146d22aaf0a5
                - paragraph [ref=e99]: 2 990 ₽
                - generic [ref=e100]:
                  - button "В корзину" [ref=e101]
                  - link "Подробнее" [ref=e102] [cursor=pointer]:
                    - /url: /product/abdf23ea-b246-4db9-a7e6-146d22aaf0a5
            - article [ref=e103]:
              - generic [ref=e104]:
                - img "Ноутбук Volta Pro 14\" Ryzen 7 16/512" [ref=e105]
                - generic [ref=e106]: Ноутбуки
              - generic [ref=e107]:
                - paragraph [ref=e108]: Volta
                - heading [level=2] [ref=e109]:
                  - link "Ноутбук Volta Pro 14\" Ryzen 7 16/512" [ref=e110] [cursor=pointer]:
                    - /url: /product/1b711bc6-82bc-486c-9f95-285146935b71
                - paragraph [ref=e111]: 89 990 ₽
                - generic [ref=e112]:
                  - button "В корзину" [ref=e113]
                  - link "Подробнее" [ref=e114] [cursor=pointer]:
                    - /url: /product/1b711bc6-82bc-486c-9f95-285146935b71
            - article [ref=e115]:
              - generic [ref=e116]:
                - img "Ноутбук Volta Air 13\" Core i5 16/256" [ref=e117]
                - generic [ref=e118]: Ноутбуки
              - generic [ref=e119]:
                - paragraph [ref=e120]: Volta
                - heading [level=2] [ref=e121]:
                  - link "Ноутбук Volta Air 13\" Core i5 16/256" [ref=e122] [cursor=pointer]:
                    - /url: /product/b03b2c27-c87b-415e-849c-b446db61a129
                - paragraph [ref=e123]: 59 990 ₽
                - generic [ref=e124]:
                  - button "В корзину" [ref=e125]
                  - link "Подробнее" [ref=e126] [cursor=pointer]:
                    - /url: /product/b03b2c27-c87b-415e-849c-b446db61a129
            - article [ref=e127]:
              - generic [ref=e128]:
                - img "Ноутбук FerroBook 15\" Ryzen 5 16/512" [ref=e129]
                - generic [ref=e130]: Ноутбуки
              - generic [ref=e131]:
                - paragraph [ref=e132]: Ferro
                - heading [level=2] [ref=e133]:
                  - link "Ноутбук FerroBook 15\" Ryzen 5 16/512" [ref=e134] [cursor=pointer]:
                    - /url: /product/c30b19e0-ade5-40a4-b105-e7822bfd3384
                - paragraph [ref=e135]: 44 990 ₽
                - generic [ref=e136]:
                  - button "В корзину" [ref=e137]
                  - link "Подробнее" [ref=e138] [cursor=pointer]:
                    - /url: /product/c30b19e0-ade5-40a4-b105-e7822bfd3384
            - article [ref=e139]:
              - generic [ref=e140]:
                - img "Ноутбук Glyph Studio 16\" Core i9 32/1TB" [ref=e141]
                - generic [ref=e142]: Ноутбуки
              - generic [ref=e143]:
                - paragraph [ref=e144]: Glyph
                - heading [level=2] [ref=e145]:
                  - link "Ноутбук Glyph Studio 16\" Core i9 32/1TB" [ref=e146] [cursor=pointer]:
                    - /url: /product/594b1f7d-b1aa-4c0c-befb-6af9327f300c
                - paragraph [ref=e147]: 189 990 ₽
                - generic [ref=e148]:
                  - button "В корзину" [ref=e149]
                  - link "Подробнее" [ref=e150] [cursor=pointer]:
                    - /url: /product/594b1f7d-b1aa-4c0c-befb-6af9327f300c
            - article [ref=e151]:
              - generic [ref=e152]:
                - img "Ноутбук Sfera Go 14\" N100 8/256" [ref=e153]
                - generic [ref=e154]: Ноутбуки
              - generic [ref=e155]:
                - paragraph [ref=e156]: Sfera
                - heading [level=2] [ref=e157]:
                  - link "Ноутбук Sfera Go 14\" N100 8/256" [ref=e158] [cursor=pointer]:
                    - /url: /product/76839b16-b2c7-4afc-9dd7-3f3f10958e37
                - paragraph [ref=e159]: 23 990 ₽
                - generic [ref=e160]:
                  - button "В корзину" [ref=e161]
                  - link "Подробнее" [ref=e162] [cursor=pointer]:
                    - /url: /product/76839b16-b2c7-4afc-9dd7-3f3f10958e37
            - article [ref=e163]:
              - generic [ref=e164]:
                - img "Смартфон NovaPhone 15 Pro 256 ГБ, Deep Black" [ref=e165]
                - generic [ref=e166]: Смартфоны
              - generic [ref=e167]:
                - paragraph [ref=e168]: NovaPhone
                - heading [level=2] [ref=e169]:
                  - link "Смартфон NovaPhone 15 Pro 256 ГБ, Deep Black" [ref=e170] [cursor=pointer]:
                    - /url: /product/2576a6ca-d64f-494e-80ac-2f81893c6914
                - paragraph [ref=e171]: 89 990 ₽
                - generic [ref=e172]:
                  - button "В корзину" [ref=e173]
                  - link "Подробнее" [ref=e174] [cursor=pointer]:
                    - /url: /product/2576a6ca-d64f-494e-80ac-2f81893c6914
            - article [ref=e175]:
              - generic [ref=e176]:
                - img "Смартфон NovaPhone 15 128 ГБ, Glacier Blue" [ref=e177]
                - generic [ref=e178]: Смартфоны
              - generic [ref=e179]:
                - paragraph [ref=e180]: NovaPhone
                - heading [level=2] [ref=e181]:
                  - link "Смартфон NovaPhone 15 128 ГБ, Glacier Blue" [ref=e182] [cursor=pointer]:
                    - /url: /product/972ec5dd-e7f9-4f78-b0e3-c35dcefd51b5
                - paragraph [ref=e183]: 54 990 ₽
                - generic [ref=e184]:
                  - button "В корзину" [ref=e185]
                  - link "Подробнее" [ref=e186] [cursor=pointer]:
                    - /url: /product/972ec5dd-e7f9-4f78-b0e3-c35dcefd51b5
            - article [ref=e187]:
              - generic [ref=e188]:
                - img "Смартфон Aurus S10 512 ГБ, Titan" [ref=e189]
                - generic [ref=e190]: Смартфоны
              - generic [ref=e191]:
                - paragraph [ref=e192]: Aurus
                - heading [level=2] [ref=e193]:
                  - link "Смартфон Aurus S10 512 ГБ, Titan" [ref=e194] [cursor=pointer]:
                    - /url: /product/15965dce-56e1-453a-ae63-92545467beb1
                - paragraph [ref=e195]: 124 990 ₽
                - generic [ref=e196]:
                  - button "В корзину" [ref=e197]
                  - link "Подробнее" [ref=e198] [cursor=pointer]:
                    - /url: /product/15965dce-56e1-453a-ae63-92545467beb1
            - article [ref=e199]:
              - generic [ref=e200]:
                - img "Смартфон Zephyr Lite 4/64 ГБ, Midnight" [ref=e201]
                - generic [ref=e202]: Смартфоны
              - generic [ref=e203]:
                - paragraph [ref=e204]: Zephyr
                - heading [level=2] [ref=e205]:
                  - link "Смартфон Zephyr Lite 4/64 ГБ, Midnight" [ref=e206] [cursor=pointer]:
                    - /url: /product/c31196a0-a21d-4e9f-a1b6-202b9928f0f2
                - paragraph [ref=e207]: 12 990 ₽
                - generic [ref=e208]:
                  - button "В корзину" [ref=e209]
                  - link "Подробнее" [ref=e210] [cursor=pointer]:
                    - /url: /product/c31196a0-a21d-4e9f-a1b6-202b9928f0f2
            - article [ref=e211]:
              - generic [ref=e212]:
                - img "Смартфон Kvant X5 8/128 ГБ, Space Grey" [ref=e213]
                - generic [ref=e214]: Смартфоны
              - generic [ref=e215]:
                - paragraph [ref=e216]: Kvant
                - heading [level=2] [ref=e217]:
                  - link "Смартфон Kvant X5 8/128 ГБ, Space Grey" [ref=e218] [cursor=pointer]:
                    - /url: /product/42aadef3-3bb9-4e67-940a-96e16047dc35
                - paragraph [ref=e219]: 34 990 ₽
                - generic [ref=e220]:
                  - button "В корзину" [ref=e221]
                  - link "Подробнее" [ref=e222] [cursor=pointer]:
                    - /url: /product/42aadef3-3bb9-4e67-940a-96e16047dc35
            - article [ref=e223]:
              - generic [ref=e224]:
                - img "Смартфон Pixelia 8a 128 ГБ, Porcelain" [ref=e225]
                - generic [ref=e226]: Смартфоны
              - generic [ref=e227]:
                - paragraph [ref=e228]: Pixelia
                - heading [level=2] [ref=e229]:
                  - link "Смартфон Pixelia 8a 128 ГБ, Porcelain" [ref=e230] [cursor=pointer]:
                    - /url: /product/b01e9384-de34-42ee-b9fe-c37ebbebad0f
                - paragraph [ref=e231]: 29 990 ₽
                - generic [ref=e232]:
                  - button "В корзину" [ref=e233]
                  - link "Подробнее" [ref=e234] [cursor=pointer]:
                    - /url: /product/b01e9384-de34-42ee-b9fe-c37ebbebad0f
            - article [ref=e235]:
              - generic [ref=e236]:
                - img "Гантель разборная IronLift 24 кг" [ref=e237]
                - generic [ref=e238]: Спорт
              - generic [ref=e239]:
                - paragraph [ref=e240]: IronLift
                - heading [level=2] [ref=e241]:
                  - link "Гантель разборная IronLift 24 кг" [ref=e242] [cursor=pointer]:
                    - /url: /product/997dda2b-19e5-443d-9bd9-7ebd31ff68af
                - paragraph [ref=e243]: 4 990 ₽
                - generic [ref=e244]:
                  - button "В корзину" [ref=e245]
                  - link "Подробнее" [ref=e246] [cursor=pointer]:
                    - /url: /product/997dda2b-19e5-443d-9bd9-7ebd31ff68af
            - article [ref=e247]:
              - generic [ref=e248]:
                - img "Коврик для йоги ZenFlex 6 мм" [ref=e249]
                - generic [ref=e250]: Спорт
              - generic [ref=e251]:
                - paragraph [ref=e252]: ZenFlex
                - heading [level=2] [ref=e253]:
                  - link "Коврик для йоги ZenFlex 6 мм" [ref=e254] [cursor=pointer]:
                    - /url: /product/426ec748-8938-414c-977a-b11067332d9b
                - paragraph [ref=e255]: 1 490 ₽
                - generic [ref=e256]:
                  - button "В корзину" [ref=e257]
                  - link "Подробнее" [ref=e258] [cursor=pointer]:
                    - /url: /product/426ec748-8938-414c-977a-b11067332d9b
            - article [ref=e259]:
              - generic [ref=e260]:
                - img "Велотренажёр PedalFlow X200" [ref=e261]
                - generic [ref=e262]: Спорт
              - generic [ref=e263]:
                - paragraph [ref=e264]: PedalFlow
                - heading [level=2] [ref=e265]:
                  - link "Велотренажёр PedalFlow X200" [ref=e266] [cursor=pointer]:
                    - /url: /product/b6f196f2-3033-4ad0-a856-905919c0f574
                - paragraph [ref=e267]: 18 990 ₽
                - generic [ref=e268]:
                  - button "В корзину" [ref=e269]
                  - link "Подробнее" [ref=e270] [cursor=pointer]:
                    - /url: /product/b6f196f2-3033-4ad0-a856-905919c0f574
            - article [ref=e271]:
              - generic [ref=e272]:
                - img "Эспандер кистевой GripMaster, 2 шт" [ref=e273]
                - generic [ref=e274]: Спорт
              - generic [ref=e275]:
                - paragraph [ref=e276]: GripMaster
                - heading [level=2] [ref=e277]:
                  - link "Эспандер кистевой GripMaster, 2 шт" [ref=e278] [cursor=pointer]:
                    - /url: /product/801ede80-24ff-488a-b6d4-7a62fa7074bc
                - paragraph [ref=e279]: 690 ₽
                - generic [ref=e280]:
                  - button "В корзину" [ref=e281]
                  - link "Подробнее" [ref=e282] [cursor=pointer]:
                    - /url: /product/801ede80-24ff-488a-b6d4-7a62fa7074bc
            - article [ref=e283]:
              - generic [ref=e284]:
                - img "Телевизор Visio 55\" 4K UHD Smart TV" [ref=e285]
                - generic [ref=e286]: Телевизоры
              - generic [ref=e287]:
                - paragraph [ref=e288]: Visio
                - heading [level=2] [ref=e289]:
                  - link "Телевизор Visio 55\" 4K UHD Smart TV" [ref=e290] [cursor=pointer]:
                    - /url: /product/1379be4f-add3-49cb-a5f3-b842a44a3c21
                - paragraph [ref=e291]: 44 990 ₽
                - generic [ref=e292]:
                  - button "В корзину" [ref=e293]
                  - link "Подробнее" [ref=e294] [cursor=pointer]:
                    - /url: /product/1379be4f-add3-49cb-a5f3-b842a44a3c21
            - article [ref=e295]:
              - generic [ref=e296]:
                - img "Телевизор Visio 43\" Full HD Smart" [ref=e297]
                - generic [ref=e298]: Телевизоры
              - generic [ref=e299]:
                - paragraph [ref=e300]: Visio
                - heading [level=2] [ref=e301]:
                  - link "Телевизор Visio 43\" Full HD Smart" [ref=e302] [cursor=pointer]:
                    - /url: /product/63706996-0137-4b1d-b325-9721eb911cdf
                - paragraph [ref=e303]: 21 990 ₽
                - generic [ref=e304]:
                  - button "В корзину" [ref=e305]
                  - link "Подробнее" [ref=e306] [cursor=pointer]:
                    - /url: /product/63706996-0137-4b1d-b325-9721eb911cdf
          - link "Показать ещё" [active] [ref=e308] [cursor=pointer]:
            - /url: /search?cursor=MTc5Njk3OTE4ODQwNDkyOTAwMHw2MzcwNjk5Ni0wMTM3LTRiMWQtYjMyNS05NzIxZWI5MTFjZGY%3D
  - contentinfo [ref=e309]: Учебный проект, вдохновлённый публичными материалами Ozon Tech. Все товары и цены — демонстрационные.
  - button "Открыть чат с ассистентом" [ref=e310]: 💬
  - alert [ref=e311]
```

# Test source

```ts
  1  | import { expect, test } from "@playwright/test";
  2  | 
  3  | // Catalog and search: the storefront reads the live compose stack — data
  4  | // assertions use seeded SKUs, not exact counts.
  5  | 
  6  | test("home page renders the storefront shell", async ({ page }) => {
  7  |   await page.goto("/");
  8  |   await expect(page).toHaveTitle(/Hypermarket/);
  9  |   await expect(page.getByRole("link", { name: "Корзина" })).toBeVisible();
  10 |   await expect(page.getByRole("link", { name: "Заказы" })).toBeVisible();
  11 |   await expect(page.getByPlaceholder("Найти на Hypermarket")).toBeVisible();
  12 | });
  13 | 
  14 | test("catalog grid shows product cards with images and prices", async ({ page }) => {
  15 |   await page.goto("/");
  16 |   const cards = page.locator("article");
  17 |   await expect(cards.first()).toBeVisible();
  18 |   // Every card carries an artwork image and a price in rubles.
  19 |   const first = cards.first();
  20 |   await expect(first.locator("img").first()).toBeVisible();
  21 |   await expect(first.getByText(/₽/)).toBeVisible();
  22 | });
  23 | 
  24 | test("search by product words returns results with facets", async ({ page }) => {
  25 |   await page.goto("/search");
  26 |   await page.getByPlaceholder("Найти на Hypermarket").fill("коврики для ванны");
  27 |   await page.keyboard.press("Enter");
  28 |   await page.waitForURL(/\/search\?q=/);
  29 | 
  30 |   // The seeded bath mats are there.
  31 |   await expect(page.getByText("AquaStep").first()).toBeVisible();
  32 |   // Facets section renders (OR-search + attribute facets chain).
  33 |   await expect(page.getByText("Может, вы искали").or(page.getByText("Результаты поиска"))).toBeVisible();
  34 | });
  35 | 
  36 | test("search with conversational filler still finds products (OR-binding)", async ({ page }) => {
  37 |   // The regression behind the OR-search fix: filler words must not break it.
  38 |   await page.goto("/search?q=" + encodeURIComponent("какие есть в продаже коврики для ванны"));
  39 |   await expect(page.getByText("AquaStep").first()).toBeVisible();
  40 | });
  41 | 
  42 | test("empty search state offers category hints", async ({ page }) => {
  43 |   await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  44 |   await expect(page.getByText("ничего не нашлось")).toBeVisible();
  45 |   await expect(page.getByText("Может, вы искали")).toBeVisible();
  46 |   const chips = page.locator("a", { hasText: "Наушники" });
  47 |   await expect(chips.first()).toBeVisible();
  48 | });
  49 | 
  50 | test("category chip re-runs the search", async ({ page }) => {
  51 |   await page.goto("/search?q=" + encodeURIComponent("жвачка для принтеров xyzzy"));
  52 |   await page.getByRole("link", { name: "Наушники" }).first().click();
  53 |   await page.waitForURL(/q=/);
  54 |   await expect(page.locator("article").first()).toBeVisible();
  55 | });
  56 | 
  57 | test("keyset pagination shows more products without duplicates", async ({ page }) => {
  58 |   await page.goto("/search");
  59 |   const more = page.getByRole("link", { name: "Показать ещё" });
  60 |   await expect(more).toBeVisible();
  61 | 
  62 |   const skus: string[] = [];
  63 |   for (let pageIdx = 0; pageIdx < 2; pageIdx++) {
  64 |     for (const sku of await page.locator("article p.font-mono").allInnerTexts()) {
  65 |       skus.push(sku);
  66 |     }
  67 |     if ((await more.count()) === 0) break;
  68 |     await more.click();
  69 |     await page.waitForLoadState("networkidle");
  70 |     const moreAfter = page.getByRole("link", { name: "Показать ещё" });
  71 |     if ((await moreAfter.count()) === 0) break;
  72 |   }
> 73 |   expect(skus.length).toBeGreaterThan(2);
     |                       ^ Error: expect(received).toBeGreaterThan(expected)
  74 |   expect(new Set(skus).size).toBe(skus.length); // keyset must not repeat rows
  75 | });
  76 | 
```