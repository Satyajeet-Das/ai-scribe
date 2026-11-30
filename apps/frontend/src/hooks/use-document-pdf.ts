"use client";

import { useCallback, useEffect, useState } from "react";
import { describeDocumentError, type DocumentError } from "@/lib/document-errors";
import { examDocumentsApi } from "@/services/exam-documents-api";

export type DocumentPdf =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "ready"; url: string }
  | { status: "error"; error: DocumentError };

export interface DocumentPdfState {
  pdf: DocumentPdf;
  retry: () => void;
}

/**
 * The original PDF of one document, fetched through the API with the teacher's
 * credentials and held in memory as a blob address (never a storage address).
 *
 * Nothing is fetched until `enabled` is true, and once it is the file is kept
 * for as long as the page is open, so hiding and showing a viewer costs nothing.
 * The blob address is released when the document changes or the page closes.
 */
export function useDocumentPdf(examId: string, documentId: string, enabled: boolean): DocumentPdfState {
  const key = `${examId}/${documentId}`;
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<({ key: string; attempt: number } & ({ url: string } | { error: DocumentError })) | null>(null);

  useEffect(() => {
    if (!enabled) return;
    const ctl = new AbortController();
    let url: string | null = null;
    examDocumentsApi
      .getFile(examId, documentId, ctl.signal)
      .then((blob) => {
        if (ctl.signal.aborted) return;
        url = URL.createObjectURL(new Blob([blob], { type: "application/pdf" }));
        setResult({ key, attempt, url });
      })
      .catch((err) => {
        if (ctl.signal.aborted) return;
        setResult({ key, attempt, error: describeDocumentError(err) });
      });
    return () => {
      ctl.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [enabled, examId, documentId, key, attempt]);

  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  let pdf: DocumentPdf = { status: "idle" };
  if (enabled) {
    // A result for another document, or an earlier attempt, is not an answer to this one.
    if (result && result.key === key && result.attempt === attempt) {
      pdf = "url" in result ? { status: "ready", url: result.url } : { status: "error", error: result.error };
    } else {
      pdf = { status: "loading" };
    }
  }
  return { pdf, retry };
}
