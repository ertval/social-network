'use client';

import React, { useEffect, useState } from 'react';

export function MSWProvider({ children }: { children: React.ReactNode }) {
  const isMockEnabled = process.env.NEXT_PUBLIC_ENABLE_MOCKS === 'true';
  const [isReady, setIsReady] = useState(!isMockEnabled);

  useEffect(() => {
    if (!isMockEnabled) {
      return;
    }

    let isMounted = true;

    async function initMSW() {
      if (typeof window !== 'undefined') {
        const { worker } = await import('./browser');
        await worker
          .start({ onUnhandledRequest: 'bypass' })
          .catch((err) => console.error('MSW initialization failed:', err));
        if (isMounted) {
          setIsReady(true);
        }
      }
    }

    initMSW();

    return () => {
      isMounted = false;
    };
  }, [isMockEnabled]);

  if (!isReady) {
    return null;
  }

  return <>{children}</>;
}
