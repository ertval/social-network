'use client';

import { useSearchParams } from 'next/navigation';

interface createPostFormProps {
  formData: FormData;
}

export default function CreatePostForm({ formData }: createPostFormProps) {
  const searchParams = useSearchParams();
  const groupId = searchParams.get('groupId');
  const isGroupPost = !!groupId;

  return (
    <div className="create-post-container">
      <h2 className="create-post-title">{groupId ? 'Create Group Post' : 'Create Post'}</h2>
    </div>
  );
}
