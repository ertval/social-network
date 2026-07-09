import AuthGuard from '@/components/AuthGuard';
import ProfileContent from '@/components/features/profile/ProfileContent';

interface ProfileByIdPageProps {
    params: Promise<{
        id: string;
    }>;
}

export default async function ProfileByIdPage({ params }: ProfileByIdPageProps) {
    const { id } = await params;

    return (
        <AuthGuard>
            <ProfileContent userId={id} />
        </AuthGuard>
    );
}