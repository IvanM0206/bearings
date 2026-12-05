import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { FakeApi } from './fakeApi';
import { renderApp } from './render';

afterEach(() => vi.unstubAllGlobals());

describe('beyond the role', () => {
  it('lists only personal topics, grouped by section', async () => {
    new FakeApi().install();
    renderApp('#/personal');
    expect(await screen.findByText('1 of 1 topics mastered')).toBeInTheDocument();
    const group = screen.getByRole('region', { name: 'Team' });
    expect(within(group).getByRole('link', { name: 'Team onboarding' })).toHaveAttribute('href', '#/topics/team/onboarding');
    expect(screen.queryByRole('link', { name: 'Risk basics' })).toBeNull();
    expect(screen.queryByRole('region', { name: 'Technical' })).toBeNull();
  });

  it('is reachable from the main navigation', async () => {
    new FakeApi().install();
    renderApp();
    const nav = await screen.findByRole('navigation', { name: 'Main' });
    expect(within(nav).getByRole('link', { name: /Beyond the role/ })).toHaveAttribute('href', '#/personal');
  });

  it('adds a personal topic to the chosen section', async () => {
    const api = new FakeApi();
    api.install();
    renderApp('#/personal');
    await userEvent.type(await screen.findByRole('textbox', { name: 'What do you want to learn?' }), 'Public speaking');
    await userEvent.selectOptions(screen.getByLabelText('Section'), 'team');
    await userEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByRole('link', { name: 'Public speaking' })).toBeInTheDocument();
    expect(api.callsTo('POST', '/sections/team/topics')[0]?.body).toEqual({ title: 'Public speaking', type: 'personal', status: 'pending' });
  });

  it('shows an empty state and asks for a section first in an empty notebook', async () => {
    const api = new FakeApi();
    api.sections = [];
    api.topics = [];
    api.install();
    renderApp('#/personal');
    expect(await screen.findByText(/Nothing here yet/)).toBeInTheDocument();
    expect(screen.getByText(/Create a section first/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add' })).toBeNull();
  });
});
