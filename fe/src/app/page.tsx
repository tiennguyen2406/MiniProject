import { TopNav } from "@/components/TopNav";
import { UserSelector } from "@/components/UserSelector";
import { getMe } from "@/lib/data/bff";
import { getDevUserFromCookie } from "@/lib/data/session";

export default async function HomePage() {
  const devUser = await getDevUserFromCookie();
  const meRes = devUser ? await getMe(devUser) : null;
  const me = meRes?.ok ? meRes.data : null;

  return (
    <div className="min-h-screen">
      <TopNav me={me} />
      <main className="mx-auto max-w-5xl space-y-6 px-6 py-8">
        <div>
          <h1 className="text-2xl font-bold text-ink">Chọn người dùng mẫu</h1>
          <p className="mt-1 text-sm text-muted">
            Chọn một tài khoản để lưu cookie dev_user và chuyển sang danh sách đơn hàng.
          </p>
        </div>

        <UserSelector currentUser={devUser} />
      </main>
    </div>
  );
}
