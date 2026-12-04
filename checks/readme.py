"""README.md's table of written patterns matches what readme_table.py generates from the results files."""
import readme_table
from checks.tree import DiskTree


def check_tree(tree):
    if "README.md" not in tree.paths():
        return ["README.md is missing"]
    try:
        actual, wanted = readme_table.current(tree)
    except ValueError as e:
        return [str(e)]
    return [] if actual == wanted else ["README.md patterns table is stale, run make readme"]


def run(root, env, tree=None):
    return check_tree(tree or DiskTree(root))
