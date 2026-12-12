import { getDb, sanitizeDbForClient } from "./store";

export interface RealtimeHighlight {
  kode_wilayah: string | null;
  nama_relawan: string;
  group_name: string;
  laz_id: string;
  nominal: number;
  nama_donatur: string;
  sumber: string;
}

export interface RealtimeEvent {
  type: "WEBHOOK" | "VERIFY" | "IMPORT" | "CONFIG";
  timestamp: string;
  highlight?: RealtimeHighlight;
}

type BroadcastListener = (chunk: Uint8Array) => void;

const MAX_SSE_CLIENTS = 200;
const BROADCAST_DEBOUNCE_MS = 350;
const SNAPSHOT_CACHE_MS = 1500;

declare global {
  // eslint-disable-next-line no-var
  var __lazmitraSseClients: Set<BroadcastListener> | undefined;
  // eslint-disable-next-line no-var
  var __lazmitraPendingEvent: RealtimeEvent | null | undefined;
  // eslint-disable-next-line no-var
  var __lazmitraFlushTimer: ReturnType<typeof setTimeout> | null | undefined;
  // eslint-disable-next-line no-var
  var __lazmitraSnapshotCache:
    | { at: number; snapshot: LiveSnapshot }
    | null
    | undefined;
}

function getSseClients(): Set<BroadcastListener> {
  if (!globalThis.__lazmitraSseClients) {
    globalThis.__lazmitraSseClients = new Set();
  }
  return globalThis.__lazmitraSseClients;
}

export function getActiveSseClientCount(): number {
  return getSseClients().size;
}

/**
 * Langganan broadcast SSE hemat memori:
 * - Dibatasi maksimal MAX_SSE_CLIENTS agar RAM VPS tetap aman.
 * - Jika penuh, koneksi tertua dilepas secara bersih.
 */
export function subscribeRealtimeChunk(
  listener: BroadcastListener
): () => void {
  const set = getSseClients();
  if (set.size >= MAX_SSE_CLIENTS) {
    const oldest = set.values().next().value;
    if (oldest) set.delete(oldest);
  }
  set.add(listener);
  return () => {
    set.delete(listener);
  };
}

/**
 * Coalesced / Debounced Broadcast:
 * Meskipun puluhan webhook masuk bersamaan, buildLiveSnapshot() hanya dijalankan
 * 1x per 350ms lalu 1 buffer Uint8Array dibagikan ke seluruh klien SSE (hemat RAM & CPU).
 */
export function publishRealtimeEvent(event: RealtimeEvent): void {
  globalThis.__lazmitraSnapshotCache = null; // invalidasi cache
  globalThis.__lazmitraPendingEvent = event;

  const set = getSseClients();
  if (set.size === 0) return; // Tidak ada penonton /live -> 0 query & 0 alokasi memori!

  if (globalThis.__lazmitraFlushTimer) return;

  globalThis.__lazmitraFlushTimer = setTimeout(async () => {
    globalThis.__lazmitraFlushTimer = null;
    const evt = globalThis.__lazmitraPendingEvent;
    globalThis.__lazmitraPendingEvent = null;

    const clients = getSseClients();
    if (clients.size === 0 || !evt) return;

    try {
      const snapshot = await buildLiveSnapshot(true);
      const payload = `event: update\ndata: ${JSON.stringify({
        event: evt,
        snapshot,
      })}\n\n`;
      const chunk = new TextEncoder().encode(payload);

      for (const send of Array.from(clients)) {
        try {
          send(chunk);
        } catch {
          clients.delete(send);
        }
      }
    } catch {
      // ignore transient DB error
    }
  }, BROADCAST_DEBOUNCE_MS);
}

export interface LiveUserRow {
  kode_wilayah: string;
  nama: string;
  slug: string;
  laz_id: string;
  laz_singkatan: string;
  laz_warna: string;
  kode_mitra: string;
  group_name: string;
  is_ketua: boolean;
  total_target_user: number;
  total_hak_salur: number;
  total_lk: number;
  trx_count: number;
  pct_target: number;
  per_mitra: Record<string, number>;
}

export interface LiveGroupRow {
  group_name: string;
  ketua_nama: string;
  ketua_kode: string;
  jumlah_anggota: number;
  anggota_aktif_menghimpun: number;
  target_group: number;
  total_target_user: number;
  total_hak_salur: number;
  total_lk: number;
  trx_count: number;
  pct_proporsional: number;
  pct_hak_salur: number;
}

export interface LiveSnapshot {
  updated_at: string;
  active_periode_nama: string;
  target_user_nominal: number;
  laz_list: Array<{
    laz_id: string;
    kode: string;
    singkatan: string;
    nama: string;
    warna_hex: string;
    hitung_target_user: boolean;
    hitung_hak_salur: boolean;
  }>;
  summary: {
    total_target_user: number;
    total_hak_salur_basis: number;
    total_hak_wilayah: number;
    total_trx_verified: number;
    total_users: number;
    users_reached_target: number;
    total_groups: number;
  };
  users: LiveUserRow[];
  groups: LiveGroupRow[];
  recent_verified: Array<{
    trx_hash: string;
    tanggal: string;
    nama_donatur: string;
    nominal: number;
    laz_id: string;
    lk: string;
    kode_wilayah: string | null;
    nama_relawan: string;
    group_name: string;
    sumber_data: string;
    created_at: string;
  }>;
}

export async function buildLiveSnapshot(
  bypassCache = false
): Promise<LiveSnapshot> {
  const now = Date.now();
  if (
    !bypassCache &&
    globalThis.__lazmitraSnapshotCache &&
    now - globalThis.__lazmitraSnapshotCache.at < SNAPSHOT_CACHE_MS
  ) {
    return globalThis.__lazmitraSnapshotCache.snapshot;
  }

  const db = sanitizeDbForClient(await getDb());
  const targetUserNominal = db.target_user_nominal ?? 10000000;
  const lazMap = new Map(db.laz.map((l) => [l.laz_id, l]));
  const progMap = new Map(db.program.map((p) => [p.program_id, p]));
  const relMap = new Map(db.relawan.map((r) => [r.kode_wilayah, r]));
  const activePeriode =
    db.periode.find((p) => p.periode_id === db.active_periode_id) ||
    db.periode[0];

  const verified = db.transaksi.filter((t) => {
    if (t.status !== "VERIFIED") return false;
    const p = progMap.get(t.program_id);
    return p ? p.aktif !== false : true;
  });

  let sumTargetUser = 0;
  let sumHakSalurBasis = 0;
  let sumHakWilayah = 0;

  // Group verified transactions by kode_wilayah
  const trxByUser = new Map<string, typeof verified>();
  for (const t of verified) {
    const l = lazMap.get(t.laz_id);
    const p = progMap.get(t.program_id);
    const incTarget = l?.hitung_target_user ?? true;
    const incHakSalur = l?.hitung_hak_salur ?? true;
    if (incTarget) sumTargetUser += t.nominal;
    if (incHakSalur) {
      sumHakSalurBasis += t.nominal;
      sumHakWilayah += Math.round(t.nominal * (p?.pct_wilayah ?? 0.75));
    }
    if (t.kode_wilayah) {
      const arr = trxByUser.get(t.kode_wilayah) || [];
      arr.push(t);
      trxByUser.set(t.kode_wilayah, arr);
    }
  }

  const users: LiveUserRow[] = db.relawan.map((r) => {
    const sub = trxByUser.get(r.kode_wilayah) || [];
    let totalTargetUser = 0;
    let totalHakSalur = 0;
    let totalLk = 0;
    const perMitra: Record<string, number> = {};

    for (const t of sub) {
      const l = lazMap.get(t.laz_id);
      const incTarget = l?.hitung_target_user ?? true;
      const incHakSalur = l?.hitung_hak_salur ?? true;
      perMitra[t.laz_id] = (perMitra[t.laz_id] || 0) + t.nominal;
      if (incTarget) totalTargetUser += t.nominal;
      if (incHakSalur) totalHakSalur += t.nominal;
      else totalLk += t.nominal;
    }

    const lazInfo = r.laz_id ? lazMap.get(r.laz_id) : undefined;
    const pctTarget =
      targetUserNominal > 0
        ? Number(((totalTargetUser / targetUserNominal) * 100).toFixed(2))
        : 0;

    return {
      kode_wilayah: r.kode_wilayah,
      nama: r.nama,
      slug: r.slug,
      laz_id: r.laz_id,
      laz_singkatan: lazInfo?.singkatan || r.laz_id || "-",
      laz_warna: lazInfo?.warna_hex || "#64748b",
      kode_mitra: r.kode_mitra || r.kode_wilayah,
      group_name: r.group_name || "Tanpa Group",
      is_ketua: Boolean(r.is_ketua),
      total_target_user: totalTargetUser,
      total_hak_salur: totalHakSalur,
      total_lk: totalLk,
      trx_count: sub.length,
      pct_target: pctTarget,
      per_mitra: perMitra,
    };
  });

  users.sort((a, b) => b.total_target_user - a.total_target_user);

  // Group aggregation (proportional percentage: sum(verified total) / (anggota_count * target_user_nominal))
  const groupBucket = new Map<string, LiveUserRow[]>();
  for (const u of users) {
    const g = u.group_name || "Tanpa Group";
    const arr = groupBucket.get(g) || [];
    arr.push(u);
    groupBucket.set(g, arr);
  }

  const groups: LiveGroupRow[] = Array.from(groupBucket.entries()).map(
    ([groupName, members]) => {
      const ketua = members.find((m) => m.is_ketua) || members[0];
      const jumlahAnggota = members.length;
      const targetGroup = jumlahAnggota * targetUserNominal;
      const totalTargetUser = members.reduce(
        (s, m) => s + m.total_target_user,
        0
      );
      const totalHakSalur = members.reduce((s, m) => s + m.total_hak_salur, 0);
      const totalLk = members.reduce((s, m) => s + m.total_lk, 0);
      const trxCount = members.reduce((s, m) => s + m.trx_count, 0);
      const aktifCount = members.filter((m) => m.total_target_user > 0).length;

      return {
        group_name: groupName,
        ketua_nama: ketua?.nama || "-",
        ketua_kode: ketua?.kode_mitra || ketua?.kode_wilayah || "-",
        jumlah_anggota: jumlahAnggota,
        anggota_aktif_menghimpun: aktifCount,
        target_group: targetGroup,
        total_target_user: totalTargetUser,
        total_hak_salur: totalHakSalur,
        total_lk: totalLk,
        trx_count: trxCount,
        pct_proporsional:
          targetGroup > 0
            ? Number(((totalTargetUser / targetGroup) * 100).toFixed(2))
            : 0,
        pct_hak_salur:
          targetGroup > 0
            ? Number(((totalHakSalur / targetGroup) * 100).toFixed(2))
            : 0,
      };
    }
  );

  groups.sort(
    (a, b) =>
      b.pct_proporsional - a.pct_proporsional ||
      b.total_target_user - a.total_target_user
  );

  const recentVerified = verified.slice(0, 12).map((t) => {
    const rel = t.kode_wilayah ? relMap.get(t.kode_wilayah) : undefined;
    return {
      trx_hash: t.trx_hash,
      tanggal: t.tanggal,
      nama_donatur: t.nama_donatur,
      nominal: t.nominal,
      laz_id: t.laz_id,
      lk: t.lk || "",
      kode_wilayah: t.kode_wilayah,
      nama_relawan: rel?.nama || "No Name",
      group_name: rel?.group_name || "-",
      sumber_data: t.sumber_data,
      created_at: t.created_at,
    };
  });

  const result: LiveSnapshot = {
    updated_at: new Date().toISOString(),
    active_periode_nama: activePeriode?.nama || "Ramadhan 1448 H",
    target_user_nominal: targetUserNominal,
    laz_list: db.laz.map((l) => ({
      laz_id: l.laz_id,
      kode: l.kode,
      singkatan: l.singkatan,
      nama: l.nama,
      warna_hex: l.warna_hex,
      hitung_target_user: l.hitung_target_user ?? true,
      hitung_hak_salur: l.hitung_hak_salur ?? true,
    })),
    summary: {
      total_target_user: sumTargetUser,
      total_hak_salur_basis: sumHakSalurBasis,
      total_hak_wilayah: sumHakWilayah,
      total_trx_verified: verified.length,
      total_users: users.length,
      users_reached_target: users.filter(
        (u) => u.total_target_user >= targetUserNominal
      ).length,
      total_groups: groups.length,
    },
    users,
    groups,
    recent_verified: recentVerified,
  };

  globalThis.__lazmitraSnapshotCache = {
    at: Date.now(),
    snapshot: result,
  };
  return result;
}
