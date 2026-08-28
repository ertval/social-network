import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import React from 'react';
import { MSWProvider } from '../MSWProvider';

vi.mock('../browser', () => ({
  worker: {
    start: vi.fn().mockResolvedValue(undefined),
  },
}));

describe('MSWProvider', () => {
  const originalEnv = process.env.NEXT_PUBLIC_ENABLE_MOCKS;

  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    process.env.NEXT_PUBLIC_ENABLE_MOCKS = originalEnv;
  });

  it('renders children immediately when mocks are disabled', () => {
    process.env.NEXT_PUBLIC_ENABLE_MOCKS = 'false';

    render(
      <MSWProvider>
        <div data-testid="child-content">App Content</div>
      </MSWProvider>
    );

    expect(screen.getByTestId('child-content')).toBeInTheDocument();
  });

  it('initializes worker and renders children when mocks are enabled', async () => {
    process.env.NEXT_PUBLIC_ENABLE_MOCKS = 'true';
    const { worker } = await import('../browser');

    render(
      <MSWProvider>
        <div data-testid="child-content">Mocked App Content</div>
      </MSWProvider>
    );

    await waitFor(() => {
      expect(worker.start).toHaveBeenCalledWith({ onUnhandledRequest: 'bypass' });
      expect(screen.getByTestId('child-content')).toBeInTheDocument();
    });
  });
});
