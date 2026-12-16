import type { components } from '../types/api';

type EnrollmentToken = components['schemas']['EnrollmentToken'];

/** A customer a token can place its machines in. */
export interface TokenCustomer {
  id: string;
  name: string;
}

/** A site a token can place its machines in, inside its customer. */
export interface TokenSite {
  id: string;
  name: string;
  organization_id: string;
}

/** Where a token places its machines: its customer, then its site when it names one. */
export function tokenPlaceName(token: EnrollmentToken, customers: TokenCustomer[], sites: TokenSite[]): string {
  const customer = customers.find((c) => c.id === token.organization_id)?.name ?? 'Unknown customer';
  const site = sites.find((s) => s.id === token.site_id)?.name;
  return site ? `${customer} / ${site}` : customer;
}

/** The request body's place fields: the customer, and the site only when one is picked. */
export function tokenPlaceFields(customerId: string, siteId: string): { organization_id: string; site_id?: string } {
  return siteId ? { organization_id: customerId, site_id: siteId } : { organization_id: customerId };
}
