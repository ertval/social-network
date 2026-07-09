import { formatRelativeDate } from '@/lib/helpers';
import { Post } from '@/lib/types';

interface ProfilePostListProps {
    profilePosts: Post[];
}

export default function ProfilePostList({ profilePosts }: ProfilePostListProps) {
    return (
        <div className="profile-section-card">
            <h3 className="profile-subsection-title">Posts ({profilePosts.length})</h3>
            <ul className="profile-post-list">
                {profilePosts.length > 0 ? (
                    profilePosts.map((post) => (
                        <li key={post.id} className="profile-post-item">
                            <p>{post.content}</p>
                            <small>
                                {formatRelativeDate(post.createdAt)} • {post.likesCount} likes • {post.commentsCount}{' '}
                                comments
                            </small>
                        </li>
                    ))
                ) : (
                    <li className="profile-empty-list-item">No posts yet.</li>
                )}
            </ul>
        </div>
    );
}
