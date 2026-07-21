'use client';

import { useState, useEffect } from 'react';
import { useParams } from 'next/navigation';
import Image from 'next/image';
import Link from 'next/link';
import { getDisplayName, getFileUrl, formatRelativeDate } from '@/lib/helpers';
import { feedPosts } from '@/mocks/posts';
import { mockGroupPosts, defaultGroupPosts } from '@/mocks/group-posts';
import { mockGroups } from '@/mocks/groups';
import { mockComments, defaultComments } from '@/mocks/comments';
import type { Post, Comment } from '@/lib/types';

export default function PostDetail() {
  const { id: postId } = useParams<{ id: string }>();
  const [post, setPost] = useState<Post | null>(null);
  const [comments, setComments] = useState<Comment[]>([]);
  const [loading, setLoading] = useState(true);
  const [liked, setLiked] = useState(false);
  const [likesCount, setLikesCount] = useState(0);

  useEffect(() => {
    // TODO: Replace with: const { data: post } = await getPost(postId);
    const allGroupPosts = Object.values(mockGroupPosts).flat();
    const allPosts = [...feedPosts, ...allGroupPosts, ...defaultGroupPosts];

    let foundPost = allPosts.find((p) => p.id === postId);

    if (foundPost?.groupId && !foundPost.group) {
      const group = mockGroups.find((g) => g.id === foundPost!.groupId);
      if (group) {
        foundPost = { ...foundPost, group: { id: group.id, title: group.title } };
      }
    }

    if (foundPost) {
      setPost(foundPost);
      setLiked(foundPost.isLiked ?? false);
      setLikesCount(foundPost.likesCount);
      setComments(mockComments[postId] || defaultComments);
    }

    setLoading(false);
  }, [postId]);

  async function handleLike() {
    const wasLiked = liked;
    setLiked(!wasLiked);
    setLikesCount((prev) => (wasLiked ? prev - 1 : prev + 1));

    try {
      // TODO: wasLiked ? await unlikePost(postId) : await likePost(postId)
    } catch {
      setLiked(wasLiked);
      setLikesCount((prev) => (wasLiked ? prev + 1 : prev - 1));
    }
  }

  if (loading) {
    return (
      <div className="post-detail-container">
        <p className="post-detail-loading">Loading post...</p>
      </div>
    );
  }

  if (!post) {
    return (
      <div className="post-detail-container">
        <p className="post-detail-not-found">Post not found.</p>
      </div>
    );
  }

  const privacyIcon = post.privacy === 'public' ? '🌍' : post.privacy === 'followers' ? '👥' : '🔒';

  return (
    <div className="post-detail-container">
      {post.group && (
        <div className="post-group-banner">
          <span className="post-group-label">Posted in</span>
          <Link href={`/groups/${post.group.id}`} className="post-group-link">
            <span className="post-group-icon">{post.group.title[0].toUpperCase()}</span>
            <span className="post-group-name">{post.group.title}</span>
          </Link>
        </div>
      )}

      <div className="post-detail-card">
        <div className="post-header">
          <Link href={`/profile/${post.userId}`} className="post-user-link">
            <Image
              src={getFileUrl(post.user.avatarUrl)}
              alt={getDisplayName(post.user)}
              width={48}
              height={48}
              className="post-avatar"
            />
            <div className="post-user-info">
              <span className="post-user-name">{getDisplayName(post.user)}</span>
              <span className="post-meta">
                @{post.user.username} · {formatRelativeDate(post.createdAt)} ·{' '}
                <span title={post.privacy}>{privacyIcon}</span>
              </span>
            </div>
          </Link>
        </div>

        <div className="post-content">
          <p className="post-text">{post.content}</p>
          {post.imageUrl && (
            <div className="post-image-wrapper">
              <Image
                src={post.imageUrl}
                alt="Post image"
                width={800}
                height={500}
                className="post-image"
                style={{ objectFit: 'cover' }}
                loading="eager"
              />
            </div>
          )}
        </div>

        <div className="post-actions">
          <button className="post-action-btn" onClick={handleLike}>
            <Image
              src="/images/icons/heart.png"
              alt={liked ? 'Unlike' : 'Like'}
              width={20}
              height={20}
              className={liked ? 'icon-liked' : 'icon-not-liked'}
            />
            <span>{likesCount} likes</span>
          </button>
          <div className="post-action-btn">
            <Image src="/images/icons/icon-comments.png" alt="Comments" width={20} height={20} />
            <span>{post.commentsCount} comments</span>
          </div>
        </div>
      </div>

      <div className="post-comments-section">
        <h3 className="post-comments-title">Comments</h3>
        {comments.length > 0 ? (
          <div className="post-comments-list">
            {comments.map((comment) => (
              <div key={comment.id} className="comment-card">
                <Link href={`/profile/${comment.userId}`} className="comment-avatar-link">
                  <Image
                    src={getFileUrl(comment.user.avatarUrl)}
                    alt={getDisplayName(comment.user)}
                    width={36}
                    height={36}
                    className="comment-avatar"
                  />
                </Link>
                <div className="comment-body">
                  <div className="comment-header">
                    <Link href={`/profile/${comment.userId}`} className="comment-user-link">
                      <span className="comment-user-name">{getDisplayName(comment.user)}</span>
                      <span className="comment-username">@{comment.user.username}</span>
                    </Link>
                    <span className="comment-time">{formatRelativeDate(comment.createdAt)}</span>
                  </div>
                  <p className="comment-content">{comment.content}</p>
                </div>
              </div>
            ))}
          </div>
        ) : (
          <p className="post-comments-empty">No comments yet. Be the first to comment!</p>
        )}
      </div>
    </div>
  );
}
