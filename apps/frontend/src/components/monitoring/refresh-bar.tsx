import { RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { ResourceError } from "@/hooks/use-remote-resource";

/** When the page was last read, a way to read it now, and why a read failed. */
export function RefreshBar({
  updatedAt,
  loading,
  error,
  onRefresh,
}: {
  updatedAt: Date | null;
  loading: boolean;
  error: ResourceError | undefined;
  onRefresh: () => void;
}) {
  const message =
    error?.kind === "notFound"
      ? "This could not be found, or you are not allowed to watch it."
      : error?.message;
  return (
    <div className="flex flex-col gap-2">
      {message && (
        <p
          role="alert"
          className="rounded-lg border border-destructive/20 bg-destructive/10 p-3 text-sm font-medium text-destructive"
        >
          {message}
        </p>
      )}
      <div className="flex items-center gap-3 text-xs text-muted-foreground">
        <span>
          {updatedAt ? `Last updated ${updatedAt.toLocaleTimeString()}` : "Loading…"}
        </span>
        <Button variant="outline" size="xs" onClick={onRefresh} disabled={loading} className="gap-1">
          <RotateCcw className="size-3" aria-hidden="true" />
          Refresh
        </Button>
      </div>
    </div>
  );
}
