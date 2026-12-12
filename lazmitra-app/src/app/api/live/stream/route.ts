import { buildLiveSnapshot, subscribeRealtimeChunk } from "@/lib/realtime";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

export async function GET(req: Request) {
  const encoder = new TextEncoder();

  const stream = new ReadableStream({
    async start(controller) {
      let closed = false;
      let unsubscribe: (() => void) | null = null;
      let heartbeat: ReturnType<typeof setInterval> | null = null;

      const cleanup = () => {
        if (closed) return;
        closed = true;
        if (heartbeat) clearInterval(heartbeat);
        if (unsubscribe) unsubscribe();
        try {
          controller.close();
        } catch {
          // already closed
        }
      };

      // Kirim snapshot awal (memakai micro-cache 1.5s bila banyak klien masuk serentak)
      try {
        const initial = await buildLiveSnapshot(false);
        if (!closed) {
          controller.enqueue(
            encoder.encode(
              `event: snapshot\ndata: ${JSON.stringify({ snapshot: initial })}\n\n`
            )
          );
        }
      } catch (err) {
        if (!closed) {
          controller.enqueue(
            encoder.encode(
              `event: error\ndata: ${JSON.stringify({
                error:
                  err instanceof Error ? err.message : "Gagal memuat snapshot",
              })}\n\n`
            )
          );
        }
      }

      // Langganan 1 shared Uint8Array chunk dari EventBus (sangat hemat RAM & CPU)
      unsubscribe = subscribeRealtimeChunk((chunk) => {
        if (closed) return;
        try {
          controller.enqueue(chunk);
        } catch {
          cleanup();
        }
      });

      // Heartbeat setiap 25 detik
      heartbeat = setInterval(() => {
        if (closed) return;
        try {
          controller.enqueue(encoder.encode(`: keepalive\n\n`));
        } catch {
          cleanup();
        }
      }, 25000);

      req.signal.addEventListener("abort", cleanup);
    },
  });

  return new Response(stream, {
    headers: {
      "Content-Type": "text/event-stream; charset=utf-8",
      "Cache-Control": "no-cache, no-transform",
      Connection: "keep-alive",
      "X-Accel-Buffering": "no",
    },
  });
}
