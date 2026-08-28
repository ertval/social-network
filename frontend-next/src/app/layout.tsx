import type { Metadata } from 'next';
import { Rubik, Poppins } from 'next/font/google';
import { AuthProvider } from '@/context/AuthContext';
import { MSWProvider } from '@/mocks/MSWProvider';
import Navbar from '@/components/Navbar';
import Footer from '@/components/Footer';
import ChatWidget from '@/components/features/chat/ChatWidget';
import '../styles/base.css';
import '../styles/layout.css';
import '../styles/navbar.css';
import '../styles/activity.css';
import '../styles/chat.css';
import '../styles/create-post.css';
import '../styles/signup-login.css';
import '../styles/home.css';
import '../styles/groups.css';
import '../styles/post.css';

// Configure Rubik font
const rubik = Rubik({
  subsets: ['latin'],
  weight: ['300', '400', '500', '600', '700', '800', '900'],
  style: ['normal', 'italic'],
  variable: '--font-rubik',
  display: 'swap',
});

// Configure Poppins font
const poppins = Poppins({
  subsets: ['latin'],
  weight: ['100', '200', '300', '400', '500', '600', '700', '800', '900'],
  style: ['normal', 'italic'],
  variable: '--font-poppins',
  display: 'swap',
});

export const metadata: Metadata = {
  title: 'Social Network',
  description: 'A real-time social networking platform',
  icons: {
    icon: '/images/icons/logo-icon.png',
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${rubik.variable} ${poppins.variable}`}
      data-scroll-behavior="smooth"
    >
      <body>
        <MSWProvider>
          {/*
           * AuthProvider wraps everything so Navbar, Footer, and every page
           * can read auth state via useAuth() — mirrors the module-level
           * _currentUser pattern from auth.js.
           */}
          <AuthProvider>
            {/* Sticky navbar — always rendered, content switches on auth state */}
            <div id="navbar-root">
              <Navbar />
            </div>

            {/* Page content injected by the router */}
            <main id="app-root">{children}</main>

            {/* Footer — always rendered */}
            <div id="footer-root">
              <Footer />
            </div>

            {/* Floating chat popup (only shows for authenticated users) */}
            <ChatWidget />
          </AuthProvider>
        </MSWProvider>
      </body>
    </html>
  );
}
