interface ErrorAlertProps {
  code?: string;
  message: string;
}

export function ErrorAlert({ code, message }: ErrorAlertProps) {
  return (
    <div className="rounded-lg border border-danger bg-danger-soft px-4 py-3 text-sm text-danger">
      <p className="font-semibold">
        {code ? `Lỗi (${code})` : "Có lỗi xảy ra"}
      </p>
      <p className="mt-0.5">{message}</p>
    </div>
  );
}
