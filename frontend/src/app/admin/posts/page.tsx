import { firstValue, pageNumber, type ListSearchParams } from "@/lib/pagination";
import { AdminPostsList } from "./PostList";

export default async function AdminPostsPage({ searchParams }: { searchParams: ListSearchParams }) {
  const params = await searchParams;
  const page = pageNumber(params.page);
  const status = firstValue(params.status) === "draft" ? "draft" : "published";
  return <AdminPostsList key={`${status}-${page}`} page={page} status={status} />;
}
