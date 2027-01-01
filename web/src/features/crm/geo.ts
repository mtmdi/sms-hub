import { useQuery } from "@tanstack/react-query";
import { api, query } from "../../api/client";

type Province = { province_id: number; name_fa: string };
type City = Province & { city_id: number };
export type Names = Record<string, string>;
export function useGeo(province?: string) {
  const p = useQuery({
    queryKey: ["geo", "provinces"],
    queryFn: () => api<{ data: Province[] }>("/geo/provinces"),
    staleTime: 300000,
  });
  const c = useQuery({
    queryKey: ["geo", "cities", province],
    queryFn: () => api<{ data: City[] }>("/geo/cities" + query({ province_id: province })),
    enabled: province !== "",
    staleTime: 300000,
  });
  const provinces: Names = {}, cities: Record<string, Names> = {};
  for (const row of p.data?.data ?? []) provinces[row.province_id] = row.name_fa;
  for (const row of c.data?.data ?? [])
    (cities[row.province_id] ??= {})[row.city_id] = row.name_fa;
  const message = p.error || c.error ? "دریافت اطلاعات جغرافیایی انجام نشد."
    : p.isLoading || c.isLoading ? "بارگیری استان و شهر…"
    : !p.data?.data?.length ? "استانی ثبت نشده است."
    : province && !c.data?.data?.length ? "شهری برای این استان ثبت نشده است." : "";
  return { provinces, cities, message };
}
