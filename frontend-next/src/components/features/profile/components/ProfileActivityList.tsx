interface ProfileActivityItem {
    id: string;
    label: string;
    when: string;
}

interface ProfileActivityListProps {
    activities: ProfileActivityItem[];
}

export default function ProfileActivityList({ activities }: ProfileActivityListProps) {
    return (
        <div className="profile-section-card">
            <h3 className="profile-subsection-title">User Activity</h3>
            <ul className="profile-activity-list">
                {activities.length > 0 ? (
                    activities.map((activity) => (
                        <li key={activity.id} className="profile-activity-item">
                            <span>{activity.label}</span>
                            <small>{activity.when}</small>
                        </li>
                    ))
                ) : (
                    <li className="profile-empty-list-item">No activity yet.</li>
                )}
            </ul>
        </div>
    );
}
