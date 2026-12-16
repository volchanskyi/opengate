import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi } from 'vitest';
import { EnrollmentTokenForm } from './EnrollmentTokenForm';
import type { components } from '../../types/api';

type EnrollmentToken = components['schemas']['EnrollmentToken'];

const customers = [
  { id: 'acme', name: 'Acme' },
  { id: 'contoso', name: 'Contoso' },
];

const sites = [
  { id: 'acme-hq', name: 'Head Office', organization_id: 'acme' },
  { id: 'acme-warehouse', name: 'Warehouse', organization_id: 'acme' },
  { id: 'contoso-office', name: 'Contoso Office', organization_id: 'contoso' },
];

function renderForm(onCreateToken = vi.fn().mockResolvedValue(undefined), enrollmentTokens: EnrollmentToken[] = []) {
  render(
    <EnrollmentTokenForm
      enrollmentTokens={enrollmentTokens}
      customers={customers}
      sites={sites}
      showTokenForm
      setShowTokenForm={vi.fn()}
      copiedField={null}
      onCopy={vi.fn()}
      onCreateToken={onCreateToken}
      onDeleteToken={vi.fn().mockResolvedValue(undefined)}
    />,
  );
  return onCreateToken;
}

describe('EnrollmentTokenForm', () => {
  it('creates a token with what was typed', async () => {
    const onCreateToken = renderForm();

    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'acme' } });
    fireEvent.change(screen.getByLabelText('Site'), { target: { value: 'acme-hq' } });
    await userEvent.type(screen.getByLabelText('Label'), 'Branch office');
    fireEvent.change(screen.getByLabelText('Max uses (0 = unlimited)'), { target: { value: '5' } });
    fireEvent.change(screen.getByLabelText('Expires in (hours)'), { target: { value: '48' } });
    await userEvent.click(screen.getByText('Create'));

    expect(onCreateToken).toHaveBeenCalledWith({
      organization_id: 'acme', site_id: 'acme-hq', label: 'Branch office', max_uses: 5, expires_in_hours: 48,
    });
  });

  it('creating stays off until a customer is picked', () => {
    renderForm();

    expect(screen.getByText('Create')).toBeDisabled();
    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'contoso' } });
    expect(screen.getByText('Create')).toBeEnabled();
  });

  it('the site picker lists only the picked customer\'s sites', () => {
    renderForm();

    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'acme' } });

    const offered = within(screen.getByLabelText('Site')).getAllByRole('option').map((o) => o.textContent);
    expect(offered).toEqual(['No site', 'Head Office', 'Warehouse']);
  });

  it('a token naming no site sends none', async () => {
    const onCreateToken = renderForm();

    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'contoso' } });
    await userEvent.click(screen.getByText('Create'));

    expect(onCreateToken).toHaveBeenCalledWith({
      organization_id: 'contoso', label: 'Quick setup', max_uses: 0, expires_in_hours: 24,
    });
  });

  it('a site picked for one customer is dropped when the customer changes', async () => {
    const onCreateToken = renderForm();

    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'acme' } });
    fireEvent.change(screen.getByLabelText('Site'), { target: { value: 'acme-hq' } });
    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'contoso' } });
    await userEvent.click(screen.getByText('Create'));

    expect(onCreateToken).toHaveBeenCalledWith(expect.not.objectContaining({ site_id: expect.anything() }));
  });

  it('after creating a token the uses and hours go back to their defaults', async () => {
    renderForm();

    fireEvent.change(screen.getByLabelText('Customer'), { target: { value: 'acme' } });
    fireEvent.change(screen.getByLabelText('Max uses (0 = unlimited)'), { target: { value: '5' } });
    fireEvent.change(screen.getByLabelText('Expires in (hours)'), { target: { value: '48' } });
    await userEvent.click(screen.getByText('Create'));

    await waitFor(() => {
      expect(screen.getByLabelText('Max uses (0 = unlimited)')).toHaveValue(0);
    });
    expect(screen.getByLabelText('Expires in (hours)')).toHaveValue(24);
  });

  it('the token list names where each token places its machines', () => {
    renderForm(undefined, [
      {
        id: 't1', token: 'a'.repeat(64), label: 'Head office rollout', created_by: 'u1',
        organization_id: 'acme', site_id: 'acme-hq', max_uses: 0, use_count: 0,
        expires_at: '2099-01-01T00:00:00Z', created_at: '2024-01-01T00:00:00Z',
      },
      {
        id: 't2', token: 'b'.repeat(64), label: 'Contoso rollout', created_by: 'u1',
        organization_id: 'contoso', max_uses: 0, use_count: 0,
        expires_at: '2099-01-01T00:00:00Z', created_at: '2024-01-01T00:00:00Z',
      },
    ]);

    const headOffice = screen.getByText('Head office rollout').closest('li');
    expect(headOffice).not.toBeNull();
    expect(within(headOffice as HTMLElement).getByText('Places in: Acme / Head Office')).toBeInTheDocument();
    const contoso = screen.getByText('Contoso rollout').closest('li');
    expect(within(contoso as HTMLElement).getByText('Places in: Contoso')).toBeInTheDocument();
  });
});
