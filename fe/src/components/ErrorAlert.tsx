interface ErrorAlertProps {
  code?: string;
  message: string;
}

export function ErrorAlert({ code, message }: ErrorAlertProps) {
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-xl border border-danger-border bg-danger-soft px-4 py-3 text-sm text-danger shadow-xs"
    >
      <span className="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-danger text-xs font-bold text-surface">
        !
      </span>
      <div className="min-w-0 space-y-0.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-semibold">Không thể thực hiện</span>
          {code && (
            <span className="rounded bg-surface/80 px-1.5 py-0.5 font-mono text-xs font-semibold text-danger">
              {code}
            </span>
          )}
        </div>
        <p className="text-ink/90">{message}</p>
      </div>
    </div>
  );
}
