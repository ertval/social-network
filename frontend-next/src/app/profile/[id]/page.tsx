import AuthGuard from '@/components/AuthGuard';
import ProfileContent from '@/components/features/profile/ProfileContent';

interface ProfileByIdPageProps {
    params: {
        id: string;
    };
}

export default function ProfileByIdPage({ params }: ProfileByIdPageProps) {
    return (
        <AuthGuard>
            <ProfileContent userId={params.id} />
        </AuthGuard>
    );
}