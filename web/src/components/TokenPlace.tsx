import type { TokenCustomer, TokenSite } from '../lib/token-place';

interface TokenPlacePickerProps {
  customers: TokenCustomer[];
  sites: TokenSite[];
  customerId: string;
  siteId: string;
  /** Receives the picked customer and site; picking another customer clears the site. */
  onChange: (customerId: string, siteId: string) => void;
}

/** Picks the customer a new token places its machines in, and one of its sites or none. */
export function TokenPlacePicker({ customers, sites, customerId, siteId, onChange }: Readonly<TokenPlacePickerProps>) {
  const customerSites = sites.filter((s) => s.organization_id === customerId);
  const selectClass = 'w-full px-3 py-1.5 bg-gray-900 border border-gray-600 rounded text-sm text-white';

  return (
    <div className="grid grid-cols-2 gap-3">
      <div>
        <label htmlFor="token-customer" className="block text-xs text-gray-400 mb-1">Customer</label>
        <select
          id="token-customer"
          value={customerId}
          onChange={(e) => onChange(e.target.value, '')}
          className={selectClass}
        >
          <option value="" disabled>Pick a customer</option>
          {customers.map((c) => (
            <option key={c.id} value={c.id}>{c.name}</option>
          ))}
        </select>
      </div>
      <div>
        <label htmlFor="token-site" className="block text-xs text-gray-400 mb-1">Site</label>
        <select
          id="token-site"
          value={siteId}
          onChange={(e) => onChange(customerId, e.target.value)}
          disabled={customerId === ''}
          className={selectClass}
        >
          <option value="">No site</option>
          {customerSites.map((s) => (
            <option key={s.id} value={s.id}>{s.name}</option>
          ))}
        </select>
      </div>
    </div>
  );
}
