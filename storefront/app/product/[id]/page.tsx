// Product card page (RSC): one product with its taxonomy attributes,
// price (promo-discounted when a campaign applies) and the cart button.
// 404 renders the "product vanished" state; gateway trouble degrades.

import Link from "next/link";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { fetchProduct, type Product } from "@/lib/api";
import { fetchProductReviews, fetchProductRating, ratingStars } from "@/lib/reviews";
import { formatPrice } from "@/lib/money";
import { AddToCartButton } from "@/components/AddToCartButton";
import { ReviewForm } from "@/components/ReviewForm";
import { DegradedBanner } from "@/components/DegradedBanner";

function discountedMinor(price: Product["price"], percent: number): number {
  const base = price.minor_units;
  const full = base * percent;
  const discount = Math.floor(full / 100) + (full % 100 >= 50 ? 1 : 0);
  return base - discount;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const product = await fetchProduct(id).catch(() => null);
  if (!product) {
    return { title: "Товар не найден — Hypermarket" };
  }
  return {
    title: `${product.title} — Hypermarket`,
    description: product.description,
    openGraph: {
      title: product.title,
      description: product.description,
      images: product.image_url ? [product.image_url] : undefined,
    },
  };
}

export default async function ProductPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const product = await fetchProduct(id).catch(() => null);
  if (product === undefined) {
    notFound();
  }
  if (!product) {
    return (
      <div className="mx-auto max-w-2xl py-16">
        <DegradedBanner>
          Каталог сейчас недоступен — попробуйте обновить страницу позже.
        </DegradedBanner>
      </div>
    );
  }

  const discounted = product.discount_percent
    ? discountedMinor(product.price, product.discount_percent)
    : undefined;

  // Reviews load best-effort: an unavailable reviews service never blocks
  // the product card itself.
  const [reviews, rating] = await Promise.all([
    fetchProductReviews(product.sku).catch(() => null),
    fetchProductRating(product.sku).catch(() => null),
  ]);

  return (
    <div className="space-y-6">
      <nav className="text-sm text-slate-500">
        <Link href="/search" className="hover:text-[#005bff]">
          Каталог
        </Link>
        <span className="mx-2">/</span>
        <span>{product.category}</span>
      </nav>

      <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
        <div className="overflow-hidden rounded-2xl bg-white shadow-sm ring-1 ring-slate-100">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={product.image_url}
            alt={product.title}
            className="aspect-square w-full object-cover"
          />
        </div>

        <div className="space-y-4">
          <p className="text-sm text-slate-400">{product.brand}</p>
          <h1 className="text-2xl font-bold leading-snug">{product.title}</h1>
          {rating && rating.count > 0 ? (
            <p className="flex items-center gap-2 text-sm text-slate-600">
              <span className="text-amber-500" aria-hidden>
                {ratingStars(rating.average)}
              </span>
              {rating.average.toFixed(1)} · {rating.count} отзыв
              {rating.count === 1 ? "" : rating.count < 5 ? "а" : "ов"}
            </p>
          ) : null}
          <p className="text-3xl font-black text-slate-900">
            {discounted !== undefined ? (
              <>
                <span className="mr-3 text-[#f91155]">
                  {formatPrice({
                    minor_units: discounted,
                    currency: product.price.currency,
                  })}
                </span>
                <span className="text-lg font-normal text-slate-400 line-through">
                  {formatPrice(product.price)}
                </span>
              </>
            ) : (
              formatPrice(product.price)
            )}
          </p>
          {product.discount_percent ? (
            <span className="inline-block rounded bg-[#f91155] px-2 py-1 text-xs font-bold text-white">
              Скидка −{product.discount_percent}% по акции
            </span>
          ) : null}

          <AddToCartButton sku={product.sku} />

          {product.description ? (
            <p className="pt-2 text-sm leading-relaxed text-slate-600">
              {product.description}
            </p>
          ) : null}
        </div>
      </div>

      {product.attributes && product.attributes.length > 0 ? (
        <section className="rounded-xl bg-white p-4 shadow-sm ring-1 ring-slate-100">
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-slate-400">
            Характеристики
          </h2>
          <dl className="grid grid-cols-1 gap-x-8 sm:grid-cols-2">
            {product.attributes.map((a) => (
              <div
                key={a.key}
                className="flex items-baseline justify-between border-b border-dashed border-slate-100 py-2"
              >
                <dt className="text-sm text-slate-500">{a.title}</dt>
                <dd className="text-sm font-medium text-slate-900">
                  {a.display}
                </dd>
              </div>
            ))}
          </dl>
        </section>
      ) : null}

      <section className="rounded-xl bg-white p-4 shadow-sm ring-1 ring-slate-100">
        <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-slate-400">
          Отзывы
        </h2>
        {reviews && reviews.reviews.length > 0 ? (
          <ul className="space-y-3">
            {reviews.reviews.map((rv) => (
              <li key={rv.id} className="rounded-lg bg-slate-50 p-3">
                <p className="flex items-center justify-between text-sm">
                  <span className="font-semibold">{rv.author}</span>
                  <span className="text-amber-500" aria-hidden>
                    {"★".repeat(rv.rating)}
                  </span>
                </p>
                <p className="mt-1 text-sm leading-relaxed text-slate-600">{rv.text}</p>
                <p className="mt-1 text-xs text-slate-400">
                  {new Date(rv.created_at).toLocaleDateString("ru-RU", {
                    day: "numeric",
                    month: "long",
                    year: "numeric",
                  })}
                </p>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-sm text-slate-500">
            {reviews
              ? "Отзывов пока нет — станьте первым!"
              : "Отзывы сейчас недоступны."}
          </p>
        )}
        <div className="mt-4">
          <ReviewForm sku={product.sku} />
        </div>
      </section>
    </div>
  );
}
