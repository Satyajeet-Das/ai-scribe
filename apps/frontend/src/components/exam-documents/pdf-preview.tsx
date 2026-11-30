"use client";

import { forwardRef } from "react";
import { AlertCircle, ChevronLeft, ChevronRight, Download, ExternalLink, FileText, Loader2, RefreshCw, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { DocumentPdf } from "@/hooks/use-document-pdf";

interface PdfPreviewProps {
  pdf: DocumentPdf;
  filename: string;
  page: number;
  pageCount: number;
  onPageChange: (page: number) => void;
  onRetry: () => void;
  onHide: () => void;
}

const linkClass =
  "inline-flex h-7 items-center gap-1 rounded-[min(var(--radius-md),12px)] border border-border bg-background px-2.5 text-[0.8rem] font-medium hover:bg-muted focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50";

/** Browsers that cannot show a PDF inside a page (many phones) would show an empty frame. */
function canEmbedPdf(): boolean {
  return typeof navigator === "undefined" || navigator.pdfViewerEnabled !== false;
}

/**
 * The teacher's original PDF, shown beside the questions so each one can be
 * checked against the paper. The file comes from the API as a blob address, so
 * it is same-origin and can sit in a frame whatever the download headers say.
 */
export const PdfPreview = forwardRef<HTMLElement, PdfPreviewProps>(function PdfPreview(
  { pdf, filename, page, pageCount, onPageChange, onRetry, onHide },
  ref
) {
  const clamped = Math.min(Math.max(1, page), Math.max(1, pageCount));
  const url = pdf.status === "ready" ? pdf.url : null;

  return (
    <section ref={ref} tabIndex={-1} aria-label="Original PDF" className="flex flex-col overflow-hidden rounded-lg border bg-card outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50">
      <div className="flex flex-wrap items-center gap-2 border-b bg-muted/40 p-2">
        <p className="mr-auto flex min-w-0 items-center gap-1.5 text-sm font-medium">
          <FileText className="size-4 shrink-0" aria-hidden="true" />
          <span className="truncate" title={filename}>
            {filename}
          </span>
        </p>
        <div className="flex items-center gap-1" role="group" aria-label="Page">
          <Button type="button" variant="outline" size="icon-sm" disabled={clamped <= 1} onClick={() => onPageChange(clamped - 1)} aria-label="Previous page">
            <ChevronLeft className="size-4" aria-hidden="true" />
          </Button>
          <span className="min-w-[5.5rem] text-center text-xs tabular-nums" aria-live="polite">
            Page {clamped} of {pageCount}
          </span>
          <Button type="button" variant="outline" size="icon-sm" disabled={clamped >= pageCount} onClick={() => onPageChange(clamped + 1)} aria-label="Next page">
            <ChevronRight className="size-4" aria-hidden="true" />
          </Button>
        </div>
        {url && (
          <>
            <a href={`${url}#page=${clamped}`} target="_blank" rel="noopener noreferrer" className={linkClass}>
              <ExternalLink className="size-3.5" aria-hidden="true" />
              Open in new tab
            </a>
            <a href={url} download={filename} className={linkClass}>
              <Download className="size-3.5" aria-hidden="true" />
              Download
            </a>
          </>
        )}
        <Button type="button" variant="ghost" size="icon-sm" onClick={onHide} aria-label="Hide the original PDF">
          <X className="size-4" aria-hidden="true" />
        </Button>
      </div>

      <div className="h-[70vh] min-h-[24rem] bg-muted/20">
        {(pdf.status === "loading" || pdf.status === "idle") && (
          <p role="status" className="flex h-full items-center justify-center gap-2 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" aria-hidden="true" />
            Loading the original PDF…
          </p>
        )}
        {pdf.status === "error" && (
          <div role="alert" className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
            <p className="flex items-center gap-2 text-sm font-medium text-destructive">
              <AlertCircle className="size-4" aria-hidden="true" />
              {pdf.error.message}
            </p>
            <Button type="button" variant="outline" size="sm" onClick={onRetry}>
              <RefreshCw className="size-4" aria-hidden="true" />
              Try again
            </Button>
          </div>
        )}
        {url && !canEmbedPdf() && (
          <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center text-sm">
            <p>This browser can&apos;t show a PDF inside the page.</p>
            <a href={`${url}#page=${clamped}`} target="_blank" rel="noopener noreferrer" className={linkClass}>
              <ExternalLink className="size-3.5" aria-hidden="true" />
              Open page {clamped} in a new tab
            </a>
          </div>
        )}
        {url && canEmbedPdf() && (
          // Remounted per page: changing only the #fragment of a loaded PDF does not always move it.
          <iframe key={`${url}-${clamped}`} src={`${url}#page=${clamped}`} title={`Original PDF, page ${clamped} of ${pageCount}`} className="h-full w-full border-0" />
        )}
      </div>
    </section>
  );
});
