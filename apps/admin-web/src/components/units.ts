"use client";

import { useQuery } from "@tanstack/react-query";

import { unwrap, type Schemas } from "@gatepass/api-client";
import { useSession } from "@gatepass/api-client/react";

export type Company = Schemas["Company"];
export type Location = Schemas["Location"];
export type Building = Schemas["Building"];
export type Floor = Schemas["Floor"];
export type Department = Schemas["Department"];

/** The companies, locations, buildings, floors and departments that the person may see. */
export function useUnits() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["units"],
    queryFn: async () => {
      const [companies, locations, buildings, floors, departments] = await Promise.all([
        unwrap(session.api.GET("/admin/companies")),
        unwrap(session.api.GET("/admin/locations")),
        unwrap(session.api.GET("/admin/buildings")),
        unwrap(session.api.GET("/admin/floors")),
        unwrap(session.api.GET("/admin/departments")),
      ]);
      return {
        companies: companies.items,
        locations: locations.items,
        buildings: buildings.items,
        floors: floors.items,
        departments: departments.items,
      };
    },
  });
}

export type Units = NonNullable<ReturnType<typeof useUnits>["data"]>;
